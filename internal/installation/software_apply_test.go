package installation

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os"
	"strings"
	"testing"
)

func softwareRequest(t *testing.T, payload protocol.ServiceInstallPayloadV2, action string) protocol.WorkspaceRequest {
	t.Helper()
	id := "10000000-0000-0000-0000-000000000001"
	before, _ := json.Marshal(payload)
	payload.JobID = id
	body, _ := json.Marshal(payload)
	plan := &software.Plan{FormatVersion: 1, Before: before, Payload: body, KeepsData: action != "RESET"}
	plan.Input.Action = action
	plan.Input.Target = software.Selection{EggID: payload.Egg.ID, Engine: "nodejs", Management: "MANAGED"}
	return protocol.WorkspaceRequest{RequestID: id, NodeID: payload.NodeID, ServiceID: payload.ServiceID, Operation: "software.apply", Args: workspacefs.Args{PlanID: id, Plan: plan, Environment: map[string]string{"TOKEN": "secret"}}}
}
func TestSoftwareValidationRunsBeforeDocker(t *testing.T) {
	payload := testPayload(t)
	calls := 0
	m, err := NewManager(payload.NodeID, "test-key", t.TempDir(), func(context.Context, ...string) (string, error) { calls++; return "", nil })
	if err != nil {
		t.Fatal(err)
	}
	state := State{ServiceID: payload.ServiceID, NodeID: payload.NodeID, Configuration: &payload, Ready: true}
	request := softwareRequest(t, payload, "RESET")
	request.Args.Plan.Input.Target.EggID = "another-egg"
	result, err := m.applySoftware(context.Background(), state, request)
	if err != nil || result.OK || result.Error != "SOFTWARE_PLAN_INVALID" || calls != 0 {
		t.Fatalf("unsafe plan executed: %#v %v calls=%d", result, err, calls)
	}
}
func TestSoftwareBackupFailureDoesNotRemoveRuntimeOrWritePendingState(t *testing.T) {
	payload := testPayload(t)
	var calls []string
	run := func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		calls = append(calls, line)
		if strings.Contains(line, "container ls") {
			return containerName(payload.ServiceID), nil
		}
		if strings.Contains(line, "json .Labels") || strings.Contains(line, "json .Config.Labels") {
			return `{"dev.tyravex.managed":"true","dev.tyravex.node":"node-1","dev.tyravex.service":"service-1"}`, nil
		}
		if strings.Contains(line, "{{.State.Running}}") {
			return "false", nil
		}
		if strings.Contains(line, "container run") {
			return `{"ok":false,"error":"BACKUP_LIMIT_REACHED"}`, nil
		}
		return "", nil
	}
	m, err := NewManager(payload.NodeID, "test-key", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	helper, err := os.CreateTemp(t.TempDir(), "helper")
	if err != nil {
		t.Fatal(err)
	}
	helper.Close()
	m.workspaceBinary = helper.Name()
	m.ConfigureWorkspaceRunner(run)
	state := State{ServiceID: payload.ServiceID, NodeID: payload.NodeID, Configuration: &payload, DiskMB: 1024, Ready: true}
	if err = m.setState(state); err != nil {
		t.Fatal(err)
	}
	result, err := m.applySoftware(context.Background(), state, softwareRequest(t, payload, "REINSTALL"))
	if err != nil || result.OK || result.Error != "SOFTWARE_BACKUP_FAILED" {
		t.Fatalf("backup failure lost: %#v %v", result, err)
	}
	for _, line := range calls {
		if line == "container rm "+containerName(payload.ServiceID) {
			t.Fatal("runtime removed before backup verification")
		}
	}
	if m.states[payload.ServiceID].SoftwarePending != "" {
		t.Fatal("pre-mutation failure left a recovery lock")
	}
}
func TestCompletedSoftwareJournalIsNotReplayed(t *testing.T) {
	payload := testPayload(t)
	m, err := NewManager(payload.NodeID, "test-key", t.TempDir(), func(context.Context, ...string) (string, error) { return "", errors.New("Docker must not be called") })
	if err != nil {
		t.Fatal(err)
	}
	state := State{ServiceID: payload.ServiceID, NodeID: payload.NodeID, Configuration: &payload, Ready: true}
	request := softwareRequest(t, payload, "REINSTALL")
	result := protocol.WorkspaceResult{OK: true, Data: map[string]any{"planId": request.Args.PlanID, "backupId": "20000000-0000-0000-0000-000000000002"}}
	if err = m.saveSoftware(softwareJournal{PlanID: request.Args.PlanID, ServiceID: payload.ServiceID, NodeID: payload.NodeID, Status: "COMPLETED", Before: state, Result: result}); err != nil {
		t.Fatal(err)
	}
	got, err := m.applySoftware(context.Background(), state, request)
	if err != nil || !got.OK || got.Data["backupId"] != result.Data["backupId"] {
		t.Fatalf("journal result not reused: %#v %v", got, err)
	}
	if _, err = m.loadSoftware(request.Args.PlanID, "other-service"); err == nil {
		t.Fatal("journal crossed service boundary")
	}
}
