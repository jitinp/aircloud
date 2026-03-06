# Guest Runner Serial Protocol

This protocol is used between host VM manager and Linux guest over the primary serial port.

## Host -> Guest

Host writes one line:

- Prefix: `DCN_JOB_JSON_BASE64:`
- Payload: base64(JSON)

JSON schema:

```json
{
  "protocol_version": 1,
  "vm_id": "vm-uuid",
  "cmd": "echo hello",
  "env": { "KEY": "VALUE" },
  "max_duration_seconds": 60,
  "output_dir": "/output"
}
```

## Guest Behavior

1. Read one command line from serial.
2. Decode base64 JSON payload.
3. Execute `cmd` in guest with `env`.
4. Collect stdout/stderr.
5. Optionally tar+gzip `/output` and base64 encode it.
6. Emit one result line to serial.
7. Cleanly power off VM.

## Guest -> Host

Guest writes one line:

- Prefix: `DCN_RESULT_JSON_BASE64:`
- Payload: base64(JSON)

JSON schema:

```json
{
  "exit_code": 0,
  "stdout": "hello\\n",
  "stderr": "",
  "output_tgz_b64": "<optional base64 tar.gz bytes>"
}
```

## Notes

- If `output_tgz_b64` is present, host extracts it into result `output/`.
- If guest does not emit a result envelope, host marks run as protocol error and includes raw serial output in `stdout`.
- Keep payload compact to avoid serial backpressure.
