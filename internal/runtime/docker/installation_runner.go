package docker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"time"
)

type boundedInstallationOutput struct{ data bytes.Buffer }

func (w *boundedInstallationOutput) Write(data []byte) (int, error) {
	size := len(data)
	remaining := 65536 - w.data.Len()
	if remaining > 0 {
		end := size
		if end > remaining {
			end = remaining
		}
		_, _ = w.data.Write(data[:end])
	}
	return size, nil
}

// RunManagedCommand is only used by fixed installation templates, never raw HTTP arguments.
// Output is bounded and stderr is discarded because application tooling may print credentials.
func (r *Runtime) RunManagedCommand(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	if len(args) >= 2 && args[0] == "container" && args[1] == "create" {
		return r.createManagedContainer(ctx, args)
	}
	command := r.newCommand(ctx, args...)
	output := &boundedInstallationOutput{}
	command.Stdout = output
	command.Stderr = io.Discard
	if err := command.Run(); err != nil {
		return "", errors.New("managed Docker operation failed")
	}
	return output.data.String(), nil
}
