package panelws

import (
	"context"
	"encoding/json"
	"errors"
	commands "github.com/Tyravex/agent/internal/command"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"testing"
	"time"
)

type testInstaller struct{ calls int }

func (i *testInstaller) Install(context.Context, protocol.ServiceInstallPayloadV2, map[string]string) error {
	i.calls++
	return nil
}
func TestInstallerRequiresCurrentOwnershipGeneration(t *testing.T) {
	ctx := context.Background()
	syncManager := commands.NewOwnershipSyncManager("node-1")
	execution, err := NewOwnershipExecution("node-1", syncManager, &ownershipExecutionTestRuntime{})
	if err != nil {
		t.Fatal(err)
	}
	installer := &testInstaller{}
	if err = execution.EnableInstallation(installer); err != nil {
		t.Fatal(err)
	}
	connection, err := execution.connections.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	if err = connection.Activate(ctx, "session-1"); err != nil {
		t.Fatal(err)
	}
	bound := execution.binder.BindOwnershipGeneration(connection.Generation()).(InstallationExecutor)
	payload := protocol.ServiceInstallPayloadV2{NodeID: "node-1", ServiceID: "service-1"}
	if err = bound.Install(ctx, payload, nil); !errors.Is(err, commands.ErrOwnershipNotReady) || installer.calls != 0 {
		t.Fatalf("unready ownership executed: %v", err)
	}
	snapshot, _ := json.Marshal(map[string]any{"type": "ownership.snapshot", "session_id": "session-1", "node_id": "node-1", "revision": 1, "ttl_seconds": 60, "assignments": []any{map[string]any{"service_id": "service-1", "node_id": "node-1", "enabled": true}}})
	if err = connection.ApplySnapshot(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	if err = bound.Install(ctx, payload, nil); err != nil || installer.calls != 1 {
		t.Fatalf("valid assignment rejected: %v", err)
	}
	replacement, err := execution.connections.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	if err = replacement.Activate(ctx, "session-2"); err != nil {
		t.Fatal(err)
	}
	var next map[string]any
	_ = json.Unmarshal(snapshot, &next)
	next["session_id"] = "session-2"
	next["revision"] = 2
	data, _ := json.Marshal(next)
	if err = replacement.ApplySnapshot(ctx, data); err != nil {
		t.Fatal(err)
	}
	if err = bound.Install(ctx, payload, nil); !errors.Is(err, commands.ErrOwnershipGenerationMismatch) || installer.calls != 1 {
		t.Fatal("stale installation executor ran")
	}
}

type cancellingInstaller struct{ started chan struct{} }

func (i *cancellingInstaller) Install(ctx context.Context, _ protocol.ServiceInstallPayloadV2, _ map[string]string) error {
	close(i.started)
	<-ctx.Done()
	return ctx.Err()
}
func TestInstallationCancelledWhenAssignmentIsRevoked(t *testing.T) {
	ctx := context.Background()
	syncManager := commands.NewOwnershipSyncManager("node-1")
	execution, err := NewOwnershipExecution("node-1", syncManager, &ownershipExecutionTestRuntime{})
	if err != nil {
		t.Fatal(err)
	}
	installer := &cancellingInstaller{started: make(chan struct{})}
	if err = execution.EnableInstallation(installer); err != nil {
		t.Fatal(err)
	}
	connection, err := execution.connections.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	if err = connection.Activate(ctx, "session-1"); err != nil {
		t.Fatal(err)
	}
	snapshot := map[string]any{"type": "ownership.snapshot", "session_id": "session-1", "node_id": "node-1", "revision": 1, "ttl_seconds": 60, "assignments": []any{map[string]any{"service_id": "service-1", "node_id": "node-1", "enabled": true}}}
	data, _ := json.Marshal(snapshot)
	if err = connection.ApplySnapshot(ctx, data); err != nil {
		t.Fatal(err)
	}
	executor := execution.binder.BindOwnershipGeneration(connection.Generation()).(InstallationExecutor)
	done := make(chan error, 1)
	go func() {
		done <- executor.Install(ctx, protocol.ServiceInstallPayloadV2{NodeID: "node-1", ServiceID: "service-1"}, nil)
	}()
	select {
	case <-installer.started:
	case <-time.After(time.Second):
		t.Fatal("installer did not start")
	}
	snapshot["revision"] = 2
	snapshot["assignments"] = []any{}
	data, _ = json.Marshal(snapshot)
	if err = connection.ApplySnapshot(ctx, data); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("revoked installer kept running")
	}
}
