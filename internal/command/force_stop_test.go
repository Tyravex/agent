package commands

import (
	"context"
	"errors"
	"testing"
)

type forceTestExecutor struct {
	fakeDockerServiceRuntime
	killed bool
}

func (e *forceTestExecutor) Kill(context.Context, string) error { e.killed = true; return nil }

func TestForceStopKeepsOwnershipLeaseAndDoesNotFallBack(t *testing.T) {
	ctx := context.Background()
	runtime := &forceTestExecutor{}
	executor := NewDockerExecutor(runtime)
	command := Command{ID: "command-1", ServiceID: "service-1", Operation: ServiceStop, Force: true}
	allowed := NewLeasedDispatcher("node-1", newLeasedTestStore(t), executor)
	if err := allowed.Execute(ctx, command); err != nil || !runtime.killed || len(runtime.calls) != 0 {
		t.Fatal("force stop did not reach optional runtime")
	}
	runtime.killed = false
	foreign := NewLeasedDispatcher("node-2", newLeasedTestStore(t), executor)
	if err := foreign.Execute(ctx, command); err == nil || runtime.killed {
		t.Fatal("foreign service was force stopped")
	}
	legacy := NewLeasedDispatcher("node-1", newLeasedTestStore(t), NewDockerExecutor(&fakeDockerServiceRuntime{}))
	if err := legacy.Execute(ctx, command); !errors.Is(err, ErrExecutorUnavailable) {
		t.Fatal("force stop fell back to a graceful stop")
	}
	command.Operation = ServiceStart
	if err := Validate(command); err == nil {
		t.Fatal("force flag accepted for startup")
	}
}
