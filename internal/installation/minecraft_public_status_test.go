package installation

import (
	"context"
	"encoding/json"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"strings"
	"testing"
	"time"
)

func stoppedStatusManager(t *testing.T) (*Manager, State, *int, *int) {
	t.Helper()
	payload := testPayload(t)
	payload.Project.Kind = "minecraft"
	helperReads, inspects := 0, 0
	run := func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		if strings.Contains(line, "container run") {
			t.Fatal("status unexpectedly started a helper")
		}
		inspects++
		if strings.Contains(line, "{{json .Config.Labels}}") {
			return `{"dev.tyravex.managed":"true","dev.tyravex.service":"service-1","dev.tyravex.node":"node-1"}`, nil
		}
		if strings.Contains(line, "{{.State.Running}} ") {
			return "false", nil
		}
		return "", nil
	}
	manager, err := NewManager(payload.NodeID, "fixture-token", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	manager.workspaceBinary = ""
	manager.ConfigureWorkspaceRunner(func(context.Context, ...string) (string, error) {
		helperReads++
		t.Fatal("stopped status used workspace helper")
		return "", nil
	})
	state := State{ServiceID: payload.ServiceID, NodeID: payload.NodeID, Configuration: &payload, Fingerprint: "fixture", DiskMB: 1024, Ready: true, Prepared: true}
	if err = manager.setState(state); err != nil {
		t.Fatal(err)
	}
	return manager, state, &helperReads, &inspects
}
func statusRequest(state State) protocol.WorkspaceRequest {
	return protocol.WorkspaceRequest{RequestID: "10000000-0000-0000-0000-000000000001", NodeID: state.NodeID, ServiceID: state.ServiceID, Operation: "minecraft.status.read"}
}
func TestStoppedMinecraftStatusNeverStartsHelper(t *testing.T) {
	manager, state, helpers, inspects := stoppedStatusManager(t)
	for n := 0; n < 3; n++ {
		result, err := manager.Workspace(context.Background(), statusRequest(state))
		if err != nil || !result.OK {
			t.Fatal(result, err)
		}
		if result.Data["state"] != "stopped" || result.Data["online"] != 0 || result.Data["max"] != nil {
			t.Fatal("fabricated stopped counts", result.Data)
		}
		if _, err = time.Parse(time.RFC3339, result.Data["measuredAt"].(string)); err != nil {
			t.Fatal(err)
		}
	}
	if *helpers != 0 || *inspects != 6 {
		t.Fatalf("unexpected dispatch: helpers=%d inspect=%d", *helpers, *inspects)
	}
}
func TestStoppedMinecraftUsesBoundedPublicLimitAndInvalidatesLateReads(t *testing.T) {
	manager, state, _, _ := stoppedStatusManager(t)
	now := time.Now()
	manager.minecraftPresentation.now = func() time.Time { return now }
	token := manager.minecraftPresentation.token(state.ServiceID, state.Fingerprint)
	manager.minecraftPresentation.remember(token, "minecraft.config.read", map[string]any{"values": map[string]any{"max-players": "64", "rcon.password": "must-not-be-cached"}})
	result, err := manager.Workspace(context.Background(), statusRequest(state))
	if err != nil || result.Data["max"] != 64 {
		t.Fatal(result, err)
	}
	encoded, _ := json.Marshal(result)
	if strings.Contains(string(encoded), "rcon") || strings.Contains(string(encoded), "must-not-be-cached") {
		t.Fatal("private configuration leaked")
	}
	now = now.Add(minecraftPublicMaxTTL + time.Second)
	result, err = manager.Workspace(context.Background(), statusRequest(state))
	if err != nil || result.Data["max"] != nil {
		t.Fatal("expired max retained", result, err)
	}
	manager.invalidateMinecraftPublicStatus(state.ServiceID)
	manager.minecraftPresentation.remember(token, "minecraft.config.read", map[string]any{"values": map[string]any{"max-players": "999"}})
	result, err = manager.Workspace(context.Background(), statusRequest(state))
	if err != nil || result.Data["max"] != nil {
		t.Fatal("invalidated read repopulated cache", result, err)
	}
}
func TestMinecraftPublicMaximumKeepsFingerprintAndServiceBoundaries(t *testing.T) {
	cache := minecraftPublicStatusCache{}
	old := cache.token("service", "first")
	cache.remember(old, "minecraft.status.read", map[string]any{"max": float64(20)})
	if cache.maximum(old) != 20 {
		t.Fatal("missing max")
	}
	next := cache.token("service", "second")
	if cache.maximum(next) != nil {
		t.Fatal("old runtime limit reused")
	}
	cache.remember(old, "minecraft.status.read", map[string]any{"max": float64(99)})
	if cache.maximum(next) != nil {
		t.Fatal("old runtime repopulated cache")
	}
	if cache.maximum(cache.token("other", "first")) != nil {
		t.Fatal("cross-service cache reuse")
	}
}
func TestMinecraftConfigReadWarmsPublicMaxWithoutRetainingProperties(t *testing.T) {
	manager, state, _, _ := stoppedStatusManager(t)
	helper, err := os.CreateTemp(t.TempDir(), "helper")
	if err != nil {
		t.Fatal(err)
	}
	helper.Close()
	manager.workspaceBinary = helper.Name()
	manager.ConfigureWorkspaceRunner(func(context.Context, ...string) (string, error) {
		return `{"ok":true,"data":{"values":{"max-players":"32","rcon.password":"private"}}}`, nil
	})
	request := statusRequest(state)
	request.Operation = "minecraft.config.read"
	if _, err = manager.Workspace(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	manager.workspaceBinary = ""
	result, err := manager.Workspace(context.Background(), statusRequest(state))
	if err != nil || result.Data["max"] != 32 {
		t.Fatal("config read did not warm max", result, err)
	}
}
func TestMinecraftConfigurationAndFileMutationsInvalidatePublicMaximum(t *testing.T) {
	for _, operation := range []string{"minecraft.config.save", "files.write"} {
		t.Run(operation, func(t *testing.T) {
			manager, state, _, _ := stoppedStatusManager(t)
			helper, err := os.CreateTemp(t.TempDir(), "helper")
			if err != nil {
				t.Fatal(err)
			}
			helper.Close()
			manager.workspaceBinary = helper.Name()
			manager.ConfigureWorkspaceRunner(func(context.Context, ...string) (string, error) {
				return `{"ok":true,"data":{"revision":"updated"}}`, nil
			})
			token := manager.minecraftPresentation.token(state.ServiceID, state.Fingerprint)
			manager.minecraftPresentation.remember(token, "minecraft.status.read", map[string]any{"max": float64(20)})
			request := statusRequest(state)
			request.Operation = operation
			request.Args.Path = "/server.properties"
			if operation == "minecraft.config.save" {
				request.Args.Tool = &mc.Input{Revision: strings.Repeat("a", 64), Values: map[string]string{"max-players": "64"}}
			}
			result, err := manager.Workspace(context.Background(), request)
			if err != nil || !result.OK {
				t.Fatal(result, err)
			}
			manager.minecraftPresentation.remember(token, "minecraft.status.read", map[string]any{"max": float64(999)})
			manager.workspaceBinary = ""
			result, err = manager.Workspace(context.Background(), statusRequest(state))
			if err != nil || result.Data["max"] != nil {
				t.Fatal("mutated configuration retained a cached maximum", result, err)
			}
		})
	}
}
