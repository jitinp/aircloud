package agent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

type SwiftClient struct {
	SocketPath string
}

func (c SwiftClient) Call(request map[string]any) (map[string]any, error) {
	conn, err := net.DialTimeout("unix", c.SocketPath, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("dial swift socket: %w", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(90 * time.Second)); err != nil {
		return nil, fmt.Errorf("set swift socket deadline: %w", err)
	}

	enc := json.NewEncoder(conn)
	if err := enc.Encode(request); err != nil {
		return nil, fmt.Errorf("encode swift request: %w", err)
	}

	r := bufio.NewReader(conn)
	line, err := r.ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("read swift response: %w", err)
	}

	var out map[string]any
	if err := json.Unmarshal(line, &out); err != nil {
		return nil, fmt.Errorf("decode swift response: %w", err)
	}
	return out, nil
}
