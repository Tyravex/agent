package installation

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os/exec"
	"strings"
	"testing"
)

func rustConsoleRequest(input string) workspacefs.Request {
	return workspacefs.Request{Operation: "rust.console", Args: workspacefs.Args{Command: input}}
}
func verifyRustApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, restarted bool) {
	t.Helper()
	m.mu.Lock()
	state := m.states[id]
	m.mu.Unlock()
	response, err := m.workspaceHelper(ctx, *state.Configuration, id+"-rust-query", rustConsoleRequest("server.port"))
	if err != nil || !response.OK || !strings.Contains(fmt.Sprint(response.Data["response"]), fmt.Sprint(port)) {
		t.Fatalf("private Rust port query failed: %v", err)
	}
	// Marker and deliberately invalid persisted port must survive/reconcile on the second start.
	script := `set -eu; test -s /data/project/server/tyravex/cfg/server.cfg; `
	if restarted {
		script += `test "$(cat /data/project/server/tyravex/cfg/owner-marker.cfg)" = 'owner-data'; ! grep -q '^server.port 1$' /data/project/server/tyravex/cfg/server.cfg`
	} else {
		script += `printf owner-data > /data/project/server/tyravex/cfg/owner-marker.cfg; printf '\nserver.port 1\n' >> /data/project/server/tyravex/cfg/server.cfg`
	}
	minecraftTestVolumeCommand(t, ctx, id, script)
}
func verifyRustNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running, OOMKilled bool
		ExitCode           int
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || (state.ExitCode != 0 && state.ExitCode != 137) {
		t.Fatal("Rust exit was neither saved quit nor exit zero")
	}
	minecraftTestVolumeCommand(t, ctx, id, `test -n "$(find /data/project/server/tyravex -maxdepth 1 -name '*.sav' -size +0c -print -quit)"`)
}
func verifyRustScheduledWipe(t *testing.T, ctx context.Context, m *Manager, id string) {
	t.Helper()
	m.mu.Lock()
	state := m.states[id]
	m.mu.Unlock()
	request := protocol.WorkspaceRequest{RequestID: "3ba329f3-544f-4bfc-b371-a4c9f098c910", NodeID: state.NodeID, ServiceID: id, Operation: "rust.wipe"}
	request.Args.Path = "map"
	request.Args.Force = true
	if _, err := m.Workspace(ctx, request); err == nil {
		t.Fatal("standard profile permitted automatic wipe")
	}
	if state.Configuration.Catalog.ProfileID != nil && *state.Configuration.Catalog.ProfileID == "staging" {
		// Staging is never opted into automated map deletion by this acceptance test.
		minecraftTestVolumeCommand(t, ctx, id, `test "$(cat /data/.rust-install-branch)" = staging; test -n "$(find /data/project/server/tyravex -maxdepth 1 -name '*.sav' -size +0c -print -quit)"; grep -qi '"betakey"[[:space:]]*"staging"' /data/project/steamapps/appmanifest_258550.acf`)
		t.Log("RUST_STAGING_BRANCH_SAVE_WIPE_DENIED_OK")
		return
	}
	// Only this disposable test state is changed; real services choose a profile before installation.
	profile := "auto-wipe"
	state.Configuration.Catalog.ProfileID = &profile
	if err := m.setState(state); err != nil {
		t.Fatal(err)
	}
	minecraftTestVolumeCommand(t, ctx, id, `printf blueprint-marker > /data/project/server/tyravex/player.blueprints.999.db`)
	result, err := m.Workspace(ctx, request)
	if err != nil || !result.OK || result.Data["verified"] != true {
		t.Fatalf("verified Rust wipe failed: %v", err)
	}
	minecraftTestVolumeCommand(t, ctx, id, `test "$(cat /data/project/server/tyravex/player.blueprints.999.db)" = blueprint-marker; test "$(cat /data/project/server/tyravex/cfg/owner-marker.cfg)" = owner-data; test -z "$(find /data/project/server/tyravex -maxdepth 1 -name '*.sav' -print -quit)"`)
}
