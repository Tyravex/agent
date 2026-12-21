package installation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const migrationTestID = "a1111111-1111-4111-8111-111111111111"

func migrationRequest(action string) protocol.WorkspaceRequest {
	return protocol.WorkspaceRequest{RequestID: "b1111111-1111-4111-8111-111111111111", NodeID: "node-1", ServiceID: "service-1", Operation: "transfer." + action, Args: workspacefs.Args{Transfer: &workspacefs.TransferInput{ID: migrationTestID, Action: action}}}
}
func migrationManager(t *testing.T, run CommandRunner) *Manager {
	t.Helper()
	m, err := NewManager("node-1", "synthetic-test-token", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	payload := testPayload(t)
	if err = m.setState(State{ServiceID: payload.ServiceID, NodeID: payload.NodeID, Configuration: &payload, Fingerprint: strings.Repeat("a", 64), Image: payload.Runtime.Image, Ready: true, Prepared: true, DiskMB: 1024}); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTransferFenceSurvivesAgentRestart(t *testing.T) {
	calls := 0
	m := migrationManager(t, func(context.Context, ...string) (string, error) {
		calls++
		return "", errors.New("unexpected docker call")
	})
	if err := m.updateState("service-1", func(s *State) error { s.TransferID = migrationTestID; s.TransferRole = "outgoing"; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, run := range []func() error{func() error { return m.Start(context.Background(), "service-1") }, func() error { return m.Restart(context.Background(), "service-1") }} {
		if err := run(); err == nil || err.Error() != "SERVICE_TRANSFER_ACTIVE" {
			t.Fatalf("fence bypassed: %v", err)
		}
	}
	reloaded, err := NewManager("node-1", "synthetic-test-token", m.store.directory, m.run)
	if err != nil {
		t.Fatal(err)
	}
	if err = reloaded.Start(context.Background(), "service-1"); err == nil || err.Error() != "SERVICE_TRANSFER_ACTIVE" {
		t.Fatalf("restart lost fence: %v", err)
	}
	if calls != 0 {
		t.Fatal("fenced action reached Docker")
	}
}
func TestTransferReceiptReplaysOnceAndRejectsChangedPayload(t *testing.T) {
	removals := 0
	run := func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		if strings.Contains(line, "inspect") {
			return `{"dev.tyravex.node":"node-1","dev.tyravex.service":"service-1","dev.tyravex.transfer":"` + migrationTestID + `"}`, nil
		}
		if len(args) > 1 && args[1] == "rm" {
			removals++
		}
		return "", nil
	}
	m := migrationManager(t, run)
	_ = m.updateState("service-1", func(s *State) error { s.TransferID = migrationTestID; s.TransferRole = "outgoing"; return nil })
	request := migrationRequest("cleanup")
	for range 2 {
		result, err := m.Transfer(context.Background(), request)
		if err != nil || !result.OK {
			t.Fatalf("cleanup failed: %+v %v", result, err)
		}
	}
	if removals != 1 {
		t.Fatalf("cleanup executed %d times", removals)
	}
	request.Args.Transfer.Scope = "backups"
	_, err := m.Transfer(context.Background(), request)
	if err == nil || err.Error() != "TRANSFER_COMMAND_CONFLICT" {
		t.Fatalf("changed replay accepted: %v", err)
	}
}
func TestTransferUnknownReceiptNeverReexecutes(t *testing.T) {
	m := migrationManager(t, func(context.Context, ...string) (string, error) {
		t.Fatal("uncertain command reexecuted")
		return "", nil
	})
	request := migrationRequest("cleanup")
	body, _ := json.Marshal(request)
	digest := sha256.Sum256(body)
	raw, _ := json.Marshal(map[string]any{"transferId": migrationTestID, "hash": hex.EncodeToString(digest[:])})
	if err := os.WriteFile(filepath.Join(m.store.directory, "transfer-"+request.RequestID+".receipt"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	_, err := m.Transfer(context.Background(), request)
	if err == nil || err.Error() != "TRANSFER_OUTCOME_UNKNOWN" {
		t.Fatalf("uncertainty was ignored: %v", err)
	}
}
func TestTransferAdoptionRequiresBothRestoredVolumes(t *testing.T) {
	m := migrationManager(t, func(context.Context, ...string) (string, error) {
		t.Fatal("unverified data reached Docker")
		return "", nil
	})
	_ = m.updateState("service-1", func(s *State) error {
		s.TransferID = migrationTestID
		s.TransferRole = "incoming"
		s.TransferCopyBackups = true
		s.TransferRestored = 1
		return nil
	})
	result, err := m.Transfer(context.Background(), migrationRequest("adopt"))
	if err != nil || result.OK || result.Error != "TRANSFER_VERIFICATION_REQUIRED" {
		t.Fatalf("incomplete backup restore accepted: %+v %v", result, err)
	}
}
func TestTransferAbortNeverDeletesForeignResources(t *testing.T) {
	m := migrationManager(t, func(_ context.Context, args ...string) (string, error) {
		if len(args) > 1 && args[1] == "rm" {
			t.Fatal("foreign resource deleted")
		}
		return `{"dev.tyravex.node":"other-node","dev.tyravex.service":"service-1","dev.tyravex.transfer":"` + migrationTestID + `"}`, nil
	})
	_ = m.updateState("service-1", func(s *State) error { s.TransferID = migrationTestID; s.TransferRole = "incoming"; return nil })
	result, err := m.Transfer(context.Background(), migrationRequest("abort"))
	if err != nil || result.OK || result.Error != "TRANSFER_VOLUME_OWNERSHIP_MISMATCH" {
		t.Fatalf("foreign resource accepted: %+v %v", result, err)
	}
	if _, err = os.Stat(filepath.Join(m.store.directory, "service-1.json")); err != nil {
		t.Fatal("protected state removed")
	}
}
func TestTransferCancelBeforeFreezeCanCleanUpAndOldReadersBlockFreeze(t *testing.T) {
	m := migrationManager(t, func(context.Context, ...string) (string, error) { return "", nil })
	result, err := m.Transfer(context.Background(), migrationRequest("release"))
	if err != nil || !result.OK {
		t.Fatalf("early release failed: %+v %v", result, err)
	}
	m.mu.Lock()
	last := m.states["service-1"].TransferLast
	m.transferReaders = map[string]int{"service-1": 1}
	m.mu.Unlock()
	if last != migrationTestID {
		t.Fatal("early cancellation cannot clean its staging")
	}
	_, err = m.Transfer(context.Background(), migrationRequest("freeze"))
	if err == nil || err.Error() != "TRANSFER_AGENT_BUSY" {
		t.Fatalf("backup reader raced source freeze: %v", err)
	}
	request := migrationRequest("probe")
	request.NodeID = "other-node"
	if _, err = m.Transfer(context.Background(), request); err == nil {
		t.Fatal("wrong node binding accepted")
	}
}
