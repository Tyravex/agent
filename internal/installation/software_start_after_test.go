package installation

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSoftwareStartAfterKeepsGateUntilCompletion(t *testing.T) {
	payload := testPayload(t)
	request := softwareRequest(t, payload, "REINSTALL")
	request.Args.Plan.Input.StartAfter = true
	var manager *Manager
	starts := 0
	run := func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		switch {
		case strings.Contains(line, "container ls"):
			return containerName(payload.ServiceID), nil
		case strings.Contains(line, "json .Labels") || strings.Contains(line, "json .Config.Labels"):
			return `{"dev.tyravex.managed":"true","dev.tyravex.node":"node-1","dev.tyravex.service":"service-1"}`, nil
		case strings.Contains(line, "{{.State.Running}}"):
			if starts > 0 {
				return "true", nil
			}
			return "false", nil
		case strings.Contains(line, "container start"):
			starts++
			if manager.states[payload.ServiceID].SoftwarePending != request.Args.PlanID {
				t.Fatal("recovery gate cleared before internal start")
			}
			if err := manager.Start(context.Background(), payload.ServiceID); err == nil || err.Error() != "SOFTWARE_RECOVERY_REQUIRED" {
				t.Fatal("external start bypassed an active recovery gate", err)
			}
			return "", nil
		case strings.Contains(line, "--entrypoint du"):
			return "0 /data", nil
		case strings.Contains(line, "container run"):
			return `{"ok":true,"data":{"backup":{"id":"20000000-0000-0000-0000-000000000002"},"verified":true}}`, nil
		default:
			return "", nil
		}
	}
	var err error
	manager, err = NewManager(payload.NodeID, "test-key", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	helper, err := os.CreateTemp(t.TempDir(), "helper")
	if err != nil {
		t.Fatal(err)
	}
	helper.Close()
	manager.workspaceBinary = helper.Name()
	manager.ConfigureWorkspaceRunner(run)
	manager.settleInterval = time.Millisecond
	state := State{ServiceID: payload.ServiceID, NodeID: payload.NodeID, Configuration: &payload, DiskMB: 1024, Ready: true, Prepared: true}
	if err = manager.setState(state); err != nil {
		t.Fatal(err)
	}
	result, err := manager.applySoftware(context.Background(), state, request)
	if err != nil || !result.OK || starts != 1 {
		t.Fatalf("start-after did not complete: %#v %v starts=%d", result, err, starts)
	}
	if manager.states[payload.ServiceID].SoftwarePending != "" {
		t.Fatal("completed operation retained gate")
	}
	journal, err := manager.loadSoftware(request.Args.PlanID, payload.ServiceID)
	if err != nil || journal.Status != "COMPLETED" {
		t.Fatal("completion journal unavailable", err)
	}
}

func TestInternalStartRejectsAnotherSoftwareOperation(t *testing.T) {
	calls := 0
	manager, err := NewManager("node-1", "test-key", t.TempDir(), func(context.Context, ...string) (string, error) { calls++; return "", nil })
	if err != nil {
		t.Fatal(err)
	}
	state := State{ServiceID: "service-1", NodeID: "node-1", SoftwarePending: "current-operation", Ready: true}
	if err = manager.setState(state); err != nil {
		t.Fatal(err)
	}
	if err = manager.start(context.Background(), state.ServiceID, "other-operation"); err == nil || err.Error() != "SOFTWARE_RECOVERY_REQUIRED" {
		t.Fatal("another operation bypassed recovery gate", err)
	}
	if calls != 0 {
		t.Fatal("rejected start reached Docker")
	}
}
