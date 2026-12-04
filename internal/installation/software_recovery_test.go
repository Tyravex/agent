package installation

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestFailedSoftwareMutationRetainsRecoveryJournalAndBlocksStart(t *testing.T) {
	payload := testPayload(t)
	run := func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		if strings.Contains(line, "container ls") {
			return containerName(payload.ServiceID), nil
		}
		if strings.Contains(line, "json .Labels") || strings.Contains(line, "json .Config.Labels") {
			return `{"dev.tyravex.managed":"true","dev.tyravex.node":"node-1","dev.tyravex.service":"service-1"}`, nil
		}
		if strings.Contains(line, "{{.State.Running}}") {
			return "false", nil
		}
		if strings.Contains(line, "-dependencies") {
			return "", errors.New("injected dependency failure")
		}
		if strings.Contains(line, "container run") {
			return `{"ok":true,"data":{"backup":{"id":"20000000-0000-0000-0000-000000000002"},"verified":true}}`, nil
		}
		return "", nil
	}
	m, err := NewManager(payload.NodeID, "test-key", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(t.TempDir(), "helper")
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	m.workspaceBinary = file.Name()
	m.ConfigureWorkspaceRunner(run)
	state := State{ServiceID: payload.ServiceID, NodeID: payload.NodeID, Configuration: &payload, DiskMB: 1024, Ready: true}
	if err = m.setState(state); err != nil {
		t.Fatal(err)
	}
	request := softwareRequest(t, payload, "REINSTALL")
	result, err := m.applySoftware(context.Background(), state, request)
	if err != nil || result.OK || result.Error != "SOFTWARE_DEPENDENCIES_FAILED" || result.Data["recoveryRequired"] != true {
		t.Fatalf("unsafe failure result: %#v %v", result, err)
	}
	journal, err := m.loadSoftware(request.Args.PlanID, payload.ServiceID)
	if err != nil || journal.Status != "FAILED" || journal.BackupID == "" {
		t.Fatal("failed operation lost its recovery snapshot", err)
	}
	if m.states[payload.ServiceID].SoftwarePending != request.Args.PlanID {
		t.Fatal("recovery gate cleared after a partial mutation")
	}
	if err = m.StartConfigured(context.Background(), payload, map[string]string{"TOKEN": "secret"}, nil); err == nil || err.Error() != "SOFTWARE_RECOVERY_REQUIRED" {
		t.Fatal("start accepted while recovery required", err)
	}
}
