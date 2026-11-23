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
	"testing"
	"time"
)

func TestWorkspaceDockerSmoke(t *testing.T) {
	if os.Getenv("TYRAVEX_WORKSPACE_SMOKE") != "1" {
		t.Skip("explicit isolated Docker smoke opt-in required")
	}
	id := fmt.Sprintf("workspace-smoke-%d", time.Now().UnixNano())
	node := "workspace-smoke-node"
	run := func(ctx context.Context, args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, "docker", args...).Output()
		return string(out), err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for _, resource := range []struct{ kind, name, format string }{{"container", containerName(id), "{{json .Config.Labels}}"}, {"volume", volumeName(id), "{{json .Labels}}"}, {"volume", "tyravex-backups-" + id, "{{json .Labels}}"}} {
			text, err := run(ctx, resource.kind, "inspect", "--format", resource.format, resource.name)
			var labels map[string]string
			if err == nil && json.Unmarshal([]byte(text), &labels) == nil && labels["dev.tyravex.node"] == node && labels["dev.tyravex.service"] == id {
				args := []string{resource.kind, "rm"}
				if resource.kind == "container" {
					args = append(args, "--force")
				}
				args = append(args, resource.name)
				if _, err = run(ctx, args...); err != nil {
					t.Error("isolated resource cleanup failed")
				}
			}
		}
	}()
	p := testPayload(t)
	p.ServiceID = id
	p.NodeID = node
	p.JobID = "workspace-smoke-job"
	p.Variables = []protocol.ServiceInstallVariable{}
	p.Resources.MemoryMB = 256
	p.Resources.DiskMB = 256
	p.Catalog.Startup.Mode = "npm-start"
	p.Catalog.Startup.Entrypoint = nil
	empty := protocol.ProjectFilesBundle{BundleID: "00000000-0000-0000-0000-000000000000", SHA256: fmt.Sprintf("%x", sha256.Sum256(nil)), Files: []protocol.ProjectFile{}}
	p.Project = protocol.ServiceGitProject{Kind: "files", BundleID: empty.BundleID, SHA256: empty.SHA256, Subdirectory: "."}
	m, err := NewManager(node, "isolated-workspace-key", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	m.workspaceBinary = os.Getenv("TYRAVEX_WORKSPACE_HELPER")
	m.ConfigureWorkspaceRunner(run)
	if !m.WorkspaceEnabled() {
		t.Fatal("compiled workspace helper required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err = m.InstallFiles(ctx, p, map[string]string{}, &empty); err != nil {
		t.Fatal(err)
	}
	sequence := 0
	call := func(operation string, args workspacefs.Args) protocol.WorkspaceResult {
		t.Helper()
		sequence++
		result, err := m.Workspace(ctx, protocol.WorkspaceRequest{NodeID: node, ServiceID: id, RequestID: fmt.Sprintf("%08x-0000-0000-0000-000000000000", sequence), Operation: operation, Args: args})
		if err != nil || !result.OK {
			t.Fatalf("%s failed: %v %s", operation, err, result.Error)
		}
		return result
	}
	call("files.write", workspacefs.Args{Path: "/package.json", ContentBase64: base64.StdEncoding.EncodeToString([]byte(`{"scripts":{"start":"node index.js"}}`))})
	script := `console.log(process.env.CUSTOM_MESSAGE);setInterval(()=>{},1000);`
	call("files.write", workspacefs.Args{Path: "/index.js", ContentBase64: base64.StdEncoding.EncodeToString([]byte(script))})
	// Runtime uploads must survive start even though the panel source descriptor stays empty.
	p.Variables = []protocol.ServiceInstallVariable{{Key: "CUSTOM_MESSAGE", Required: false}}
	if err = m.StartConfigured(ctx, p, map[string]string{"CUSTOM_MESSAGE": "workspace-ready"}, &empty); err != nil {
		t.Fatal(err)
	}
	status := call("runtime.status", workspacefs.Args{})
	if status.Data["running"] != true {
		t.Fatal("runtime did not start")
	}
	sequence++
	_, err = m.Workspace(ctx, protocol.WorkspaceRequest{NodeID: node, ServiceID: id, RequestID: fmt.Sprintf("%08x-0000-0000-0000-000000000000", sequence), Operation: "backup.create"})
	if err == nil {
		t.Fatal("accepted backup while service running")
	}
	if err = m.Stop(ctx, id); err != nil {
		t.Fatal(err)
	}
	backup := call("backup.create", workspacefs.Args{})
	raw, _ := json.Marshal(backup.Data["backup"])
	var entry struct {
		ID string `json:"id"`
	}
	json.Unmarshal(raw, &entry)
	read := call("files.read", workspacefs.Args{Path: "/index.js"})
	call("files.write", workspacefs.Args{Path: "/index.js", ExpectedHash: read.Data["sha256"].(string), ContentBase64: base64.StdEncoding.EncodeToString([]byte("changed"))})
	call("backup.restore", workspacefs.Args{BackupID: entry.ID})
	if err = m.StartConfigured(ctx, p, map[string]string{"CUSTOM_MESSAGE": "workspace-updated"}, &empty); err != nil {
		t.Fatal(err)
	}
	output, err := run(ctx, "container", "exec", containerName(id), "node", "-e", `if(process.env.CUSTOM_MESSAGE!=='workspace-updated')process.exit(1)`)
	if err != nil {
		t.Fatal("environment replacement failed", output)
	}
	t.Log("empty install -> runtime uploads -> start -> status -> stop -> backup -> edit -> safety restore -> new environment -> start: PASS")
}
