package installation

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// This proof creates only uniquely labeled, disposable Docker resources.
func TestSoftwareDockerReinstallResetRestore(t *testing.T) {
	if os.Getenv("TYRAVEX_SOFTWARE_DOCKER_TEST") != "1" {
		t.Skip("requires explicit disposable Docker opt-in")
	}
	id := fmt.Sprintf("software-proof-%d", time.Now().UnixNano())
	node := id + "-node"
	run := func(ctx context.Context, args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		if err != nil {
			t.Logf("Docker proof failed: %.1000s", out)
		}
		return string(out), err
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		for _, kind := range []string{"container", "volume"} {
			format := "{{.Name}}"
			args := []string{"volume", "ls", "--filter", "label=dev.tyravex.node=" + node, "--format", format}
			if kind == "container" {
				args = []string{"container", "ls", "--all", "--filter", "label=dev.tyravex.node=" + node, "--format", "{{.Names}}"}
			}
			names, _ := run(ctx, args...)
			for _, name := range strings.Fields(names) {
				remove := []string{kind, "rm"}
				if kind == "container" {
					remove = append(remove, "--force")
				}
				remove = append(remove, name)
				if _, err := run(ctx, remove...); err != nil {
					t.Error("owned proof resource cleanup failed")
				}
			}
		}
	})
	payload := testPayload(t)
	payload.NodeID = node
	payload.ServiceID = id
	payload.JobID = "proof-install"
	payload.Variables = []protocol.ServiceInstallVariable{}
	payload.Catalog.Startup.Mode = "node-file"
	entry := "index.js"
	payload.Catalog.Startup.Entrypoint = &entry
	empty := protocol.ProjectFilesBundle{BundleID: "00000000-0000-0000-0000-000000000000", SHA256: fmt.Sprintf("%x", sha256.Sum256(nil)), Files: []protocol.ProjectFile{}}
	payload.Project = protocol.ServiceGitProject{Kind: "files", Subdirectory: ".", BundleID: empty.BundleID, SHA256: empty.SHA256}
	m, err := NewManager(node, "proof-key", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	m.workspaceBinary = os.Getenv("TYRAVEX_WORKSPACE_HELPER")
	m.ConfigureWorkspaceRunner(run)
	m.settleInterval = 100 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	if err = m.InstallFiles(ctx, payload, map[string]string{}, &empty); err != nil {
		t.Fatal(err)
	}
	sequence := 10
	call := func(operation string, args workspacefs.Args) protocol.WorkspaceResult {
		t.Helper()
		sequence++
		result, err := m.Workspace(ctx, protocol.WorkspaceRequest{NodeID: node, ServiceID: id, RequestID: fmt.Sprintf("%08x-0000-0000-0000-000000000000", sequence), Operation: operation, Args: args})
		if err != nil || !result.OK {
			t.Fatalf("%s failed: %v %s", operation, err, result.Error)
		}
		return result
	}
	write := func(name, content string) {
		call("files.write", workspacefs.Args{Path: name, ContentBase64: base64.StdEncoding.EncodeToString([]byte(content))})
	}
	write("/package.json", `{"name":"software-proof","version":"1.0.0","private":true}`)
	write("/index.js", `console.log('software-proof-ready');setInterval(()=>{},1000);`)
	write("/world.txt", "preserved-user-data")
	apply := func(action string, restore string) (string, string) {
		t.Helper()
		sequence++
		current := *m.states[id].Configuration
		request := softwareRequest(t, current, action)
		planID := fmt.Sprintf("%08x-0000-0000-0000-000000000000", sequence)
		request.RequestID = planID
		request.Args.PlanID = planID
		request.Args.Environment = map[string]string{}
		request.Args.Plan.RestoreOperationID = restore
		next := current
		next.JobID = planID
		raw, _ := json.Marshal(next)
		request.Args.Plan.Payload = raw
		result, err := m.Workspace(ctx, request)
		if err != nil || !result.OK {
			t.Fatalf("%s failed: %#v %v", action, result, err)
		}
		backup, _ := result.Data["backupId"].(string)
		return planID, backup
	}
	reinstall, backup := apply("REINSTALL", "")
	if backup == "" {
		t.Fatal("missing full-volume backup")
	}
	status := call("runtime.status", workspacefs.Args{})
	if status.Data["running"] != false {
		t.Fatal("reinstallation started service without consent")
	}
	if _, err = m.loadSoftware(reinstall, id); err != nil {
		t.Fatal(err)
	}
	reset, _ := apply("RESET", "")
	listing := call("files.list", workspacefs.Args{Path: "/"})
	encoded, _ := json.Marshal(listing.Data)
	if strings.Contains(string(encoded), "world.txt") {
		t.Fatal("reset retained old project files")
	}
	apply("RESTORE", reset)
	data := call("files.read", workspacefs.Args{Path: "/world.txt"})
	encoded, _ = json.Marshal(data.Data)
	if !strings.Contains(string(encoded), base64.StdEncoding.EncodeToString([]byte("preserved-user-data"))) {
		t.Fatal("restore did not recover user data")
	}
	if m.states[id].SoftwarePending != "" {
		t.Fatal("completed restore retained recovery lock")
	}
	if err = m.StartConfigured(ctx, *m.states[id].Configuration, map[string]string{}, &empty); err != nil {
		t.Fatal("restored runtime cannot start", err)
	}
	t.Log("Reinstall preserved files, reset removed them, restore recovered them, and the restored runtime started.")
}
