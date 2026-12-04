package installation

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
)

func TestSoftwareVanillaChangeDockerProof(t *testing.T) {
	if os.Getenv("TYRAVEX_SETTINGS_PROOF") != "1" {
		t.Skip("requires explicit isolated Docker opt-in")
	}
	var payload protocol.ServiceInstallPayloadV2
	raw, err := os.ReadFile(os.Getenv("TYRAVEX_SETTINGS_FIXTURE"))
	if err != nil || json.Unmarshal(raw, &payload) != nil {
		t.Fatal("public Minecraft fixture unavailable")
	}
	id := fmt.Sprintf("settings-proof-%d", time.Now().UnixNano())
	node := id + "-node"
	payload.ServiceID, payload.NodeID, payload.JobID = id, node, "settings-proof-install"
	payload.Variables = []protocol.ServiceInstallVariable{}
	payload.Network = nil
	payload.Resources.MemoryMB, payload.Resources.CPUPercent, payload.Resources.DiskMB = 256, 100, 1024
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	payload.Project.HostPort, payload.Project.HostIP = listener.Addr().(*net.TCPAddr).Port, "127.0.0.1"
	listener.Close()
	run := func(ctx context.Context, args ...string) (string, error) {
		output, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		if strings.Contains(string(output), `"ok":false`) {
			t.Log("isolated helper result:", string(output))
		}
		return string(output), err
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		for _, kind := range []string{"container", "volume"} {
			args := []string{kind, "ls", "--filter", "label=dev.tyravex.node=" + node, "--format", "{{.Name}}"}
			if kind == "container" {
				args = []string{kind, "ls", "--all", "--filter", "label=dev.tyravex.node=" + node, "--format", "{{.Names}}"}
			}
			names, _ := run(ctx, args...)
			for _, name := range strings.Fields(names) {
				if !strings.Contains(name, id) {
					t.Error("unexpected cleanup target")
					continue
				}
				remove := []string{kind, "rm"}
				if kind == "container" {
					remove = append(remove, "--force")
				}
				remove = append(remove, name)
				if _, e := run(ctx, remove...); e != nil {
					t.Error("isolated resource cleanup failed")
				}
			}
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	manager, err := NewManager(node, "isolated-proof-token", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	manager.workspaceBinary = os.Getenv("TYRAVEX_SETTINGS_HELPER")
	manager.ConfigureWorkspaceRunner(run)
	manager.settleInterval = 100 * time.Millisecond
	if err = manager.Install(ctx, payload, map[string]string{}); err != nil {
		t.Fatal("isolated Vanilla install:", err)
	}
	request := softwareRequest(t, payload, "CHANGE")
	request.Args.Environment = map[string]string{}
	request.Args.Plan.Input.Target.Engine = "vanilla"
	result, err := manager.Workspace(ctx, request)
	if err != nil || !result.OK {
		t.Fatalf("Vanilla CHANGE failed: %#v %v", result, err)
	}
	state := manager.states[id]
	if state.SoftwarePending != "" || !state.Ready {
		t.Fatal("successful change retained recovery gate")
	}
	running, err := run(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
	if err != nil || strings.TrimSpace(running) != "false" {
		t.Fatal("change unexpectedly started service")
	}
	t.Log("Vanilla installation and CHANGE completed on disposable resources")
	current := *manager.states[id].Configuration
	marker, err := manager.workspaceHelper(ctx, current, "30000000-0000-0000-0000-000000000001", workspacefs.Request{Operation: "files.write", Args: workspacefs.Args{Path: "/settings-proof.txt", ContentBase64: base64.StdEncoding.EncodeToString([]byte("preserved-data"))}})
	if err != nil || !marker.OK {
		t.Fatal("cannot create isolated preservation marker")
	}
	makeRequest := func(action, planID, restore string) protocol.WorkspaceRequest {
		p := *manager.states[id].Configuration
		r := softwareRequest(t, p, action)
		r.RequestID = planID
		r.Args.PlanID = planID
		r.Args.Environment = map[string]string{}
		r.Args.Plan.Input.Target.Engine = "vanilla"
		r.Args.Plan.RestoreOperationID = restore
		p.JobID = planID
		r.Args.Plan.Payload, _ = json.Marshal(p)
		return r
	}
	manager.ConfigureWorkspaceRunner(func(ctx context.Context, args ...string) (string, error) {
		for _, arg := range args {
			if strings.HasPrefix(arg, "type=bind,source=") && strings.HasSuffix(arg, ",target=/request,readonly") {
				directory := strings.TrimSuffix(strings.TrimPrefix(arg, "type=bind,source="), ",target=/request,readonly")
				body, _ := os.ReadFile(filepath.Join(directory, "request.json"))
				var helper struct {
					Operation string `json:"operation"`
				}
				_ = json.Unmarshal(body, &helper)
				if helper.Operation == "software.publish" {
					return `{"ok":false,"error":"SOFTWARE_STAGE_INVALID"}`, nil
				}
			}
		}
		return run(ctx, args...)
	})
	failedID := "10000000-0000-0000-0000-000000000002"
	failed, err := manager.Workspace(ctx, makeRequest("CHANGE", failedID, ""))
	if err != nil || failed.OK || failed.Error != "SOFTWARE_STAGE_INVALID" || failed.Data["recoveryRequired"] != true {
		t.Fatalf("failed publish did not retain a recoverable result: %#v %v", failed, err)
	}
	manager.ConfigureWorkspaceRunner(run)
	restored, err := manager.Workspace(ctx, makeRequest("RESTORE", "10000000-0000-0000-0000-000000000003", failedID))
	if err != nil || !restored.OK {
		t.Fatalf("isolated recovery failed: %#v %v", restored, err)
	}
	if manager.states[id].SoftwarePending != "" {
		t.Fatal("verified restore retained recovery gate")
	}
	read, err := manager.workspaceHelper(ctx, *manager.states[id].Configuration, "30000000-0000-0000-0000-000000000002", workspacefs.Request{Operation: "files.read", Args: workspacefs.Args{Path: "/settings-proof.txt"}})
	if err != nil || !read.OK || read.Data["contentBase64"] != base64.StdEncoding.EncodeToString([]byte("preserved-data")) {
		t.Fatal("recovery did not preserve the safety backup's data")
	}
	t.Log("Forced publish failure and verified RESTORE completed; preservation marker survived")
}
