package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	jobRequestPrefix = "DCN_JOB_JSON_BASE64:"
	jobResultPrefix  = "DCN_RESULT_JSON_BASE64:"
	guestReadyMarker = "DCN_GUEST_READY"
)

var envKeyRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type guestCommandEnvelope struct {
	ProtocolVersion    int               `json:"protocol_version"`
	VMID               string            `json:"vm_id"`
	Cmd                string            `json:"cmd"`
	Env                map[string]string `json:"env"`
	MaxDurationSeconds int               `json:"max_duration_seconds"`
	OutputDir          string            `json:"output_dir"`
}

type guestResultEnvelope struct {
	ExitCode     int32  `json:"exit_code"`
	Stdout       string `json:"stdout"`
	Stderr       string `json:"stderr"`
	OutputTgzB64 string `json:"output_tgz_b64,omitempty"`
}

type options struct {
	devicePath     string
	shellPath      string
	runUser        string
	shutdown       bool
	maxStdoutBytes int
	maxStderrBytes int
	maxOutputBytes int64
}

func main() {
	opts := parseFlags()
	logger := log.New(os.Stderr, "dcn-guest-runner: ", log.LstdFlags|log.LUTC)

	if err := ensureDevtmpfs(); err != nil {
		logger.Printf("devtmpfs setup warning: %v", err)
	}

	device, devicePath, err := openControlDevice(opts.devicePath)
	if err != nil {
		logger.Fatalf("open control device: %v", err)
	}
	defer device.Close()
	logger.Printf("using control device %s", devicePath)
	_, _ = io.WriteString(device, guestReadyMarker+"\n")

	reader := bufio.NewReader(device)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			logger.Fatalf("read command line: %v", err)
		}

		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, jobRequestPrefix) {
			continue
		}

		request, decodeErr := decodeRequest(line)
		result := guestResultEnvelope{}
		if decodeErr != nil {
			result.ExitCode = 2
			result.Stderr = fmt.Sprintf("invalid request: %v", decodeErr)
		} else {
			result = runRequest(request, opts)
		}

		if err := writeResult(device, result); err != nil {
			logger.Printf("write result failed: %v", err)
		}

		if opts.shutdown {
			attemptShutdown(logger)
			return
		}
	}
}

func parseFlags() options {
	var opts options
	flag.StringVar(&opts.devicePath, "device", "/dev/hvc0", "serial device used for host control channel")
	flag.StringVar(&opts.shellPath, "shell", "/bin/sh", "shell used to execute job commands")
	flag.StringVar(&opts.runUser, "run-user", "dcn", "guest user to run job command as; empty keeps current user")
	flag.BoolVar(&opts.shutdown, "shutdown", true, "power off guest after completing one command")
	flag.IntVar(&opts.maxStdoutBytes, "max-stdout-bytes", 2*1024*1024, "maximum captured stdout bytes")
	flag.IntVar(&opts.maxStderrBytes, "max-stderr-bytes", 2*1024*1024, "maximum captured stderr bytes")
	flag.Int64Var(&opts.maxOutputBytes, "max-output-archive-bytes", 16*1024*1024, "maximum tar.gz bytes encoded in output_tgz_b64")
	flag.Parse()
	return opts
}

func ensureDevtmpfs() error {
	if err := os.MkdirAll("/dev", 0o755); err != nil {
		return err
	}
	if err := syscall.Mount("devtmpfs", "/dev", "devtmpfs", 0, ""); err != nil {
		// EBUSY means /dev already mounted.
		if errors.Is(err, syscall.EBUSY) {
			return nil
		}
		return err
	}
	return nil
}

func openControlDevice(preferred string) (*os.File, string, error) {
	candidates := []string{}
	if preferred != "" {
		candidates = append(candidates, preferred)
	}
	for _, fallback := range []string{"/dev/hvc0", "/dev/console", "/dev/ttyAMA0", "/dev/ttyS0"} {
		if fallback == preferred {
			continue
		}
		candidates = append(candidates, fallback)
	}

	var errs []string
	for _, path := range candidates {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err == nil {
			return f, path, nil
		}
		errs = append(errs, fmt.Sprintf("%s: %v", path, err))
	}
	return nil, "", fmt.Errorf("no usable control device found (%s)", strings.Join(errs, "; "))
}

func decodeRequest(line string) (guestCommandEnvelope, error) {
	payloadB64 := strings.TrimPrefix(line, jobRequestPrefix)
	payload, err := base64.StdEncoding.DecodeString(payloadB64)
	if err != nil {
		return guestCommandEnvelope{}, fmt.Errorf("decode base64: %w", err)
	}

	var req guestCommandEnvelope
	if err := json.Unmarshal(payload, &req); err != nil {
		return guestCommandEnvelope{}, fmt.Errorf("decode json: %w", err)
	}

	if req.Cmd == "" {
		return guestCommandEnvelope{}, fmt.Errorf("cmd is required")
	}
	if req.ProtocolVersion != 1 {
		return guestCommandEnvelope{}, fmt.Errorf("unsupported protocol_version: %d", req.ProtocolVersion)
	}
	if req.MaxDurationSeconds <= 0 {
		req.MaxDurationSeconds = 60
	}
	if req.OutputDir == "" {
		req.OutputDir = "/output"
	}
	if req.Env == nil {
		req.Env = map[string]string{}
	}

	return req, nil
}

func runRequest(req guestCommandEnvelope, opts options) guestResultEnvelope {
	if err := os.MkdirAll(req.OutputDir, 0o755); err != nil {
		return guestResultEnvelope{ExitCode: 1, Stderr: fmt.Sprintf("create output dir: %v", err)}
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(req.MaxDurationSeconds)*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, opts.shellPath, "-lc", req.Cmd)
	cmd.Env = buildEnv(req)
	cmd.Dir = "/"

	if cred, home, err := lookupCredential(opts.runUser); err == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: cred}
		cmd.Env = withEnv(cmd.Env, "HOME", home)
	} else if opts.runUser != "" {
		cmd.Env = withEnv(cmd.Env, "HOME", "/")
	}

	stdoutBuf := newCappedBuffer(opts.maxStdoutBytes)
	stderrBuf := newCappedBuffer(opts.maxStderrBytes)
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	runErr := cmd.Run()
	exitCode := int32(0)
	if runErr != nil {
		exitCode = 1
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = int32(exitErr.ExitCode())
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			exitCode = -1
			stderrBuf.AppendString("\ncommand timed out\n")
		} else {
			stderrBuf.AppendString("\nrun error: " + runErr.Error() + "\n")
		}
	}

	result := guestResultEnvelope{
		ExitCode: exitCode,
		Stdout:   stdoutBuf.String(),
		Stderr:   stderrBuf.String(),
	}
	if stdoutBuf.Truncated() {
		result.Stdout += "\n[stdout truncated]\n"
	}
	if stderrBuf.Truncated() {
		result.Stderr += "\n[stderr truncated]\n"
	}

	archiveData, archiveErr := tarGzDirectory(req.OutputDir, opts.maxOutputBytes)
	if archiveErr != nil {
		result.Stderr += "\noutput archive error: " + archiveErr.Error() + "\n"
	} else if len(archiveData) > 0 {
		result.OutputTgzB64 = base64.StdEncoding.EncodeToString(archiveData)
	}

	return result
}

func buildEnv(req guestCommandEnvelope) []string {
	envMap := map[string]string{
		"PATH":       "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"LANG":       "C.UTF-8",
		"OUTPUT_DIR": req.OutputDir,
	}
	for key, value := range req.Env {
		if envKeyRegex.MatchString(key) {
			envMap[key] = value
		}
	}

	env := make([]string, 0, len(envMap))
	for key, value := range envMap {
		env = append(env, key+"="+value)
	}
	return env
}

func withEnv(env []string, key, value string) []string {
	prefix := key + "="
	for i := range env {
		if strings.HasPrefix(env[i], prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

func lookupCredential(runUser string) (*syscall.Credential, string, error) {
	if runUser == "" {
		return nil, "", fmt.Errorf("run-user not set")
	}

	u, err := user.Lookup(runUser)
	if err != nil {
		return nil, "", err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return nil, "", err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return nil, "", err
	}

	return &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}, u.HomeDir, nil
}

func writeResult(writer io.Writer, result guestResultEnvelope) error {
	payload, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("marshal result: %w", err)
	}
	line := jobResultPrefix + base64.StdEncoding.EncodeToString(payload) + "\n"
	_, err = io.WriteString(writer, line)
	if err != nil {
		return fmt.Errorf("write line: %w", err)
	}
	return nil
}

func attemptShutdown(logger *log.Logger) {
	commands := [][]string{
		{"/sbin/poweroff", "-f"},
		{"/sbin/halt", "-f"},
		{"poweroff", "-f"},
		{"halt", "-f"},
	}

	for _, command := range commands {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := exec.CommandContext(ctx, command[0], command[1:]...).Run()
		cancel()
		if err == nil {
			return
		}
		logger.Printf("shutdown command failed (%s): %v", strings.Join(command, " "), err)
	}
}

type cappedBuffer struct {
	max       int
	buf       bytes.Buffer
	truncated bool
}

func newCappedBuffer(max int) *cappedBuffer {
	if max <= 0 {
		max = 1024
	}
	return &cappedBuffer{max: max}
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	remaining := c.max - c.buf.Len()
	if remaining <= 0 {
		c.truncated = true
		return len(p), nil
	}
	if len(p) > remaining {
		_, _ = c.buf.Write(p[:remaining])
		c.truncated = true
		return len(p), nil
	}
	_, _ = c.buf.Write(p)
	return len(p), nil
}

func (c *cappedBuffer) AppendString(s string) {
	_, _ = c.Write([]byte(s))
}

func (c *cappedBuffer) String() string {
	return c.buf.String()
}

func (c *cappedBuffer) Truncated() bool {
	return c.truncated
}

type cappedWriter struct {
	w   io.Writer
	max int64
	n   int64
}

func (c *cappedWriter) Write(p []byte) (int, error) {
	if c.n+int64(len(p)) > c.max {
		return 0, fmt.Errorf("archive exceeds limit %d bytes", c.max)
	}
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func tarGzDirectory(root string, maxBytes int64) ([]byte, error) {
	info, err := os.Stat(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("output_dir is not a directory")
	}

	var raw bytes.Buffer
	limitWriter := &cappedWriter{w: &raw, max: maxBytes}
	gz := gzip.NewWriter(limitWriter)
	tw := tar.NewWriter(gz)

	fileCount := 0
	walkErr := filepath.Walk(root, func(path string, fileInfo os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root || fileInfo.IsDir() {
			return nil
		}
		if !fileInfo.Mode().IsRegular() {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		hdr, err := tar.FileInfoHeader(fileInfo, "")
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := io.Copy(tw, file); err != nil {
			return err
		}
		fileCount++
		return nil
	})
	if walkErr != nil {
		_ = tw.Close()
		_ = gz.Close()
		return nil, walkErr
	}

	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	if fileCount == 0 {
		return nil, nil
	}

	return raw.Bytes(), nil
}
