package installation

import (
	"context"
	"errors"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os"
	"strings"
	"testing"
)

func TestMinecraftLostResultRequiresAcknowledgementAndTombstonesQueuedWork(t *testing.T) {
	p := testPayload(t)
	p.Project.Kind = "minecraft"
	calls := 0
	run := func(_ context.Context, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "container run") {
			calls++
			return "", errors.New("lost transport")
		}
		return "", nil
	}
	m, e := NewManager(p.NodeID, "key", t.TempDir(), run)
	if e != nil {
		t.Fatal(e)
	}
	helper, e := os.CreateTemp(t.TempDir(), "helper")
	if e != nil {
		t.Fatal(e)
	}
	helper.Close()
	m.workspaceBinary = helper.Name()
	m.ConfigureWorkspaceRunner(run)
	state := State{ServiceID: p.ServiceID, NodeID: p.NodeID, Configuration: &p, Ready: true, DiskMB: 1024}
	if e = m.setState(state); e != nil {
		t.Fatal(e)
	}
	id := "30000000-0000-4000-8000-000000000001"
	request := protocol.WorkspaceRequest{RequestID: id, ServiceID: p.ServiceID, NodeID: p.NodeID, Operation: "minecraft.config.save", Args: workspacefs.Args{Tool: &mc.Input{Revision: strings.Repeat("a", 64), Values: map[string]string{"motd": "new"}}}}
	result, e := m.minecraftTools(context.Background(), state, request, false)
	if e != nil || result.Error != "MC_OUTCOME_UNKNOWN" || m.states[p.ServiceID].MinecraftPending != id {
		t.Fatal("uncertain result lost", result, e)
	}
	if e = m.Start(context.Background(), p.ServiceID); e == nil || e.Error() != "MC_RECOVERY_REQUIRED" {
		t.Fatal("start did not fail closed", e)
	}
	if e = m.Restart(context.Background(), p.ServiceID); e == nil || e.Error() != "MC_RECOVERY_REQUIRED" {
		t.Fatal("restart did not fail closed", e)
	}
	next := m.states[p.ServiceID]
	request.Operation = "minecraft.recovery.acknowledge"
	request.RequestID = "30000000-0000-4000-8000-000000000002"
	request.Args.Tool = &mc.Input{RequestIDs: []string{id}}
	result, e = m.minecraftTools(context.Background(), next, request, false)
	if e != nil || !result.OK || m.states[p.ServiceID].MinecraftPending != "" {
		t.Fatal("ack failed", result, e)
	}
	request.RequestID = id
	request.Operation = "minecraft.config.save"
	request.Args.Tool = &mc.Input{Revision: strings.Repeat("a", 64)}
	result, e = m.minecraftTools(context.Background(), m.states[p.ServiceID], request, false)
	if e != nil || result.Error != "MC_OUTCOME_ACKNOWLEDGED" || calls != 1 {
		t.Fatal("queued mutation was replayed", result, e, calls)
	}
}
func TestMinecraftJournalRejectsForeignService(t *testing.T) {
	m, e := NewManager("node", "key", t.TempDir(), func(context.Context, ...string) (string, error) { return "", nil })
	if e != nil {
		t.Fatal(e)
	}
	id := "30000000-0000-4000-8000-000000000003"
	if e = m.saveMinecraftJournal(minecraftJournal{ID: id, ServiceID: "s1", NodeID: "node", Status: "COMPLETED"}); e != nil {
		t.Fatal(e)
	}
	if _, e = m.loadMinecraftJournal(id, "s2"); e == nil {
		t.Fatal("foreign journal accepted")
	}
}
