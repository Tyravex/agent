package docker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"time"
)

type boundedWorkspaceOutput struct {
	data  bytes.Buffer
	limit int
}

func (w *boundedWorkspaceOutput) Write(data []byte) (int, error) {
	size := len(data)
	remaining := w.limit - w.data.Len()
	if remaining > 0 {
		end := size
		if end > remaining {
			end = remaining
		}
		_, _ = w.data.Write(data[:end])
	}
	return size, nil
}
func (r *Runtime) RunWorkspaceCommand(ctx context.Context, args ...string) (string, error) {
	// Callers retain their shorter read deadlines; software operations can verify full snapshots.
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	command := r.newCommand(ctx, args...)
	output := &boundedWorkspaceOutput{limit: 12 * 1024 * 1024}
	command.Stdout = output
	command.Stderr = io.Discard
	if len(args) > 1 && args[0] == "container" && args[1] == "logs" {
		output.limit = 65536
		command.Stderr = output
	}
	if err := command.Run(); err != nil {
		return "", errors.New("WORKSPACE_DOCKER_FAILED")
	}
	return output.data.String(), nil
}
