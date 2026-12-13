package docker

import (
	"context"
	"errors"
	"github.com/moby/moby/client"
	"strings"
	"time"
	"unicode"
)

// RunServiceInput writes application stdin. It never executes a shell or a new process.
func (r *Runtime) RunServiceInput(ctx context.Context, name, input string) error {
	if !strings.HasPrefix(name, "tyravex-") || !safeID.MatchString(strings.TrimPrefix(name, "tyravex-")) || !validConsoleLine(input) {
		return errors.New("CONSOLE_INVALID_COMMAND")
	}
	local, err := NewLocalClient(r.host)
	if err != nil {
		return errors.New("CONSOLE_UNAVAILABLE")
	}
	defer local.Close()
	attached, err := local.api.ContainerAttach(ctx, name, client.ContainerAttachOptions{Stream: true, Stdin: true})
	if err != nil {
		return errors.New("CONSOLE_ATTACH_FAILED")
	}
	defer attached.Close()
	deadline := time.Now().Add(5 * time.Second)
	if value, ok := ctx.Deadline(); ok && value.Before(deadline) {
		deadline = value
	}
	_ = attached.Conn.SetWriteDeadline(deadline)
	_, err = attached.Conn.Write([]byte(input + "\n"))
	if err != nil {
		return errors.New("CONSOLE_INPUT_UNKNOWN")
	}
	return nil
}
func validConsoleLine(value string) bool {
	if len(value) == 0 || len(value) > 1024 || strings.TrimSpace(value) == "" {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
