package installation

import (
	"context"
	"sync/atomic"
	"time"
)

type workspaceTimingKey struct{}
type workspaceTiming struct{ dockerNanos atomic.Int64 }

func recordDockerTime(ctx context.Context, started time.Time) {
	if timing, ok := ctx.Value(workspaceTimingKey{}).(*workspaceTiming); ok {
		timing.dockerNanos.Add(int64(time.Since(started)))
	}
}

func (m *Manager) workspaceCommand(ctx context.Context, args ...string) (string, error) {
	started := time.Now()
	defer recordDockerTime(ctx, started)
	return m.workspaceRun(ctx, args...)
}
