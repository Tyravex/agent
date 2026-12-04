package installation

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
)

func TestMinecraftConsoleAvailabilityRequiresPrivateControlsAndRedactsHelperData(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[enabled], func(t *testing.T) {
			payload := testPayload(t)
			payload.Project.Kind, payload.Project.Subdirectory = "minecraft", "."
			id := "123e4567-e89b-42d3-a456-426614174000"
			calls := 0
			var requested workspacefs.Request
			run := func(_ context.Context, args ...string) (string, error) {
				if len(args) > 1 && args[0] == "container" && args[1] == "run" {
					calls++
					for _, arg := range args {
						if strings.HasPrefix(arg, "type=bind,source=") && strings.Contains(arg, ",target=/request,readonly") {
							directory := strings.TrimSuffix(strings.TrimPrefix(arg, "type=bind,source="), ",target=/request,readonly")
							data, err := os.ReadFile(filepath.Join(directory, "request.json"))
							if err != nil {
								t.Fatal(err)
							}
							if err := json.Unmarshal(data, &requested); err != nil {
								t.Fatal(err)
							}
						}
					}
					result, _ := json.Marshal(protocol.WorkspaceResult{OK: true, Data: map[string]any{"controlsEnabled": enabled, "rcon.password": "helper-secret-must-not-leave-agent"}})
					return string(result), nil
				}
				return "{}", nil
			}
			manager, err := NewManager(payload.NodeID, "test-key", t.TempDir(), run)
			if err != nil {
				t.Fatal(err)
			}
			helper := filepath.Join(t.TempDir(), "helper")
			if err := os.WriteFile(helper, []byte("test"), 0600); err != nil {
				t.Fatal(err)
			}
			manager.workspaceBinary = helper
			manager.ConfigureWorkspaceRunner(run)
			state := State{ServiceID: payload.ServiceID, NodeID: payload.NodeID, Configuration: &payload, Ready: true}
			request := protocol.WorkspaceRequest{RequestID: id, NodeID: payload.NodeID, ServiceID: payload.ServiceID, Operation: "runtime.console"}
			result, err := manager.runtimeConsole(context.Background(), state, request, true)
			if err != nil || !result.OK || result.Data["supported"] != enabled {
				t.Fatalf("unexpected availability: %#v %v", result.Data, err)
			}
			want := "CONTROLS_REQUIRED"
			if enabled {
				want = "RCON_INPUT"
			}
			if result.Data["reason"] != want || calls != 1 || requested.Operation != "minecraft.console.read" || requested.MinecraftLive || requested.Args.Command != "" {
				t.Fatalf("availability ran an unexpected operation: %#v", requested)
			}
			encoded, _ := json.Marshal(result)
			if strings.Contains(string(encoded), "secret") || strings.Contains(string(encoded), "password") {
				t.Fatal("private helper data escaped")
			}
		})
	}
}

func TestStoppedMinecraftConsoleNeverSendsACommand(t *testing.T) {
	payload := testPayload(t)
	payload.Project.Kind = "minecraft"
	calls := 0
	manager, err := NewManager(payload.NodeID, "test-key", t.TempDir(), func(context.Context, ...string) (string, error) { calls++; return "", nil })
	if err != nil {
		t.Fatal(err)
	}
	request := protocol.WorkspaceRequest{Operation: "runtime.input", Args: workspacefs.Args{Command: "list"}}
	_, err = manager.runtimeConsole(context.Background(), State{Configuration: &payload}, request, false)
	if err == nil || err.Error() != "CONSOLE_SERVICE_STOPPED" || calls != 0 {
		t.Fatalf("stopped console dispatched: %v calls=%d", err, calls)
	}
}
