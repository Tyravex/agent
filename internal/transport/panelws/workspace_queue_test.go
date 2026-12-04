package panelws

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func awaitQueueSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(2 * time.Second):
		t.Fatal("workspace queue did not progress")
	}
}

func TestWorkspaceReadBurstWaitsWithinTwoWorkerLimit(t *testing.T) {
	q := newWorkspaceQueue(2, 32, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{}, 6)
	done := make(chan struct{}, 6)
	release := make(chan struct{})
	var active, peak, count, expired atomic.Int32
	for i := 0; i < 6; i++ {
		if !q.submit(ctx, func() {
			n := active.Add(1)
			for old := peak.Load(); n > old; old = peak.Load() {
				if peak.CompareAndSwap(old, n) {
					break
				}
			}
			started <- struct{}{}
			<-release
			count.Add(1)
			active.Add(-1)
			done <- struct{}{}
		}, func() { expired.Add(1) }) {
			t.Fatal("short read burst was rejected")
		}
	}
	awaitQueueSignal(t, started)
	awaitQueueSignal(t, started)
	if peak.Load() != 2 {
		t.Fatal("unexpected execution concurrency", peak.Load())
	}
	close(release)
	for i := 0; i < 6; i++ {
		awaitQueueSignal(t, done)
	}
	if count.Load() != 6 || peak.Load() != 2 || expired.Load() != 0 {
		t.Fatal("lost, over-parallelized or repeated work", count.Load(), peak.Load(), expired.Load())
	}
}

func TestWorkspaceQueueBoundsAdmissionAndDropsCancelledRequests(t *testing.T) {
	q := newWorkspaceQueue(1, 3, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{}, 1)
	done := make(chan struct{}, 1)
	var executed, expired atomic.Int32
	if !q.submit(ctx, func() { executed.Add(1); started <- struct{}{}; <-ctx.Done(); done <- struct{}{} }, func() { expired.Add(1) }) {
		t.Fatal("first request rejected")
	}
	awaitQueueSignal(t, started)
	for i := 0; i < 2; i++ {
		if !q.submit(ctx, func() { executed.Add(1) }, func() { expired.Add(1) }) {
			t.Fatal("admission below limit rejected")
		}
	}
	if q.submit(ctx, func() { executed.Add(1) }, func() { expired.Add(1) }) {
		t.Fatal("unbounded queue admission")
	}
	cancel()
	awaitQueueSignal(t, done)
	deadline := time.After(2 * time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for len(q.pending) != 0 {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("cancelled work leaked queue admission")
		}
	}
	if executed.Load() != 1 || expired.Load() != 0 {
		t.Fatal("cancelled work was executed or reported as busy", executed.Load(), expired.Load())
	}
}

func TestExpiredQueuedMutationNeverExecutesAfterWorkerBecomesFree(t *testing.T) {
	q := newWorkspaceQueue(1, 2, 20*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	done := make(chan struct{}, 1)
	expired := make(chan struct{}, 1)
	if !q.submit(ctx, func() { started <- struct{}{}; <-release; done <- struct{}{} }, func() { t.Error("running work expired") }) {
		t.Fatal("first request rejected")
	}
	awaitQueueSignal(t, started)
	var mutations atomic.Int32
	if !q.submit(ctx, func() { mutations.Add(1) }, func() { expired <- struct{}{} }) {
		t.Fatal("queued request rejected early")
	}
	awaitQueueSignal(t, expired)
	close(release)
	awaitQueueSignal(t, done)
	if mutations.Load() != 0 {
		t.Fatal("expired mutation executed")
	}
}
