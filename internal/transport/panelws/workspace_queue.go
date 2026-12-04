package panelws

import (
	"context"
	"time"
)

// Admission is bounded separately from execution so a short read burst cannot
// occupy unlimited goroutines or immediately starve readiness checks.
type workspaceQueue struct {
	workers chan struct{}
	pending chan struct{}
	wait    time.Duration
}

func newWorkspaceQueue(workers, capacity int, wait time.Duration) *workspaceQueue {
	return &workspaceQueue{workers: make(chan struct{}, workers), pending: make(chan struct{}, capacity), wait: wait}
}

func (q *workspaceQueue) submit(ctx context.Context, execute, expired func()) bool {
	if ctx.Err() != nil {
		return false
	}
	select {
	case q.pending <- struct{}{}:
	default:
		return false
	}
	go func() {
		defer func() { <-q.pending }()
		timer := time.NewTimer(q.wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if ctx.Err() == nil {
				expired()
			}
			return
		case q.workers <- struct{}{}:
			defer func() { <-q.workers }()
		}
		if ctx.Err() == nil {
			execute()
		}
	}()
	return true
}
