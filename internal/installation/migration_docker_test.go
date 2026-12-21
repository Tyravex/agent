package installation

import (
	"context"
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

// Two resource namespaces emulate separate Docker hosts. Panel preflight rejects a real same-engine transfer.
func TestTransferDockerTwoNamespaces(t *testing.T) {
	if os.Getenv("TYRAVEX_TRANSFER_SMOKE") != "1" {
		t.Skip("explicit isolated transfer Docker opt-in required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	id := fmt.Sprintf("transfer-smoke-%d", time.Now().UnixNano())
	transferID := "a1111111-1111-4111-8111-111111111111"
	raw := func(ctx context.Context, args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		return string(out), err
	}
	type host struct {
		manager *Manager
		run     CommandRunner
		node    string
		prefix  string
	}
	hosts := []*host{}
	for _, side := range []string{"source", "target"} {
		node := id + "-" + side
		prefix := node + "-"
		rewrite := func(args []string) []string {
			result := append([]string{}, args...)
			for i, value := range result {
				for _, name := range []string{containerName(id), volumeName(id), "tyravex-backups-" + id, "tyravex-transfer-" + transferID} {
					value = strings.ReplaceAll(value, name, prefix+name)
				}
				result[i] = value
			}
			return result
		}
		run := func(ctx context.Context, args ...string) (string, error) { return raw(ctx, rewrite(args)...) }
		manager, err := NewManager(node, "synthetic-transfer-token", t.TempDir(), run)
		if err != nil {
			t.Fatal(err)
		}
		manager.workspaceBinary = os.Getenv("TYRAVEX_WORKSPACE_HELPER")
		manager.ConfigureWorkspaceRunner(run)
		if !manager.WorkspaceEnabled() {
			t.Fatal("compiled Linux helper required")
		}
		manager.settleInterval = time.Millisecond
		hosts = append(hosts, &host{manager, run, node, prefix})
	}
	defer func() {
		cleanupCtx, c := context.WithTimeout(context.Background(), 45*time.Second)
		defer c()
		for _, host := range hosts {
			for _, resource := range []struct{ kind, name, format string }{{"container", containerName(id), "{{json .Config.Labels}}"}, {"volume", volumeName(id), "{{json .Labels}}"}, {"volume", "tyravex-backups-" + id, "{{json .Labels}}"}, {"volume", "tyravex-transfer-" + transferID, "{{json .Labels}}"}} {
				text, err := host.run(cleanupCtx, resource.kind, "inspect", "--format", resource.format, resource.name)
				var labels map[string]string
				if err == nil && json.Unmarshal([]byte(text), &labels) == nil && labels["dev.tyravex.node"] == host.node && labels["dev.tyravex.service"] == id {
					args := []string{resource.kind, "rm"}
					if resource.kind == "container" {
						args = append(args, "--force")
					}
					args = append(args, resource.name)
					if _, err = host.run(cleanupCtx, args...); err != nil {
						t.Error("isolated transfer resource cleanup failed")
					}
				}
			}
		}
	}()
	source, target := hosts[0], hosts[1]
	p := testPayload(t)
	p.ServiceID = id
	p.NodeID = source.node
	p.Variables = []protocol.ServiceInstallVariable{}
	p.Resources.MemoryMB = 256
	p.Resources.DiskMB = 128
	p.Catalog.Startup.Mode = "node-file"
	entrypoint := "index.js"
	p.Catalog.Startup.Entrypoint = &entrypoint
	empty := protocol.ProjectFilesBundle{BundleID: "00000000-0000-0000-0000-000000000000", SHA256: strings.Repeat("0", 64), Files: []protocol.ProjectFile{}}
	// Empty-file digest is protocol-validated before installation.
	empty.SHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	p.Project = protocol.ServiceGitProject{Kind: "files", BundleID: empty.BundleID, SHA256: empty.SHA256, Subdirectory: "."}
	if err := source.manager.InstallFiles(ctx, p, map[string]string{}, &empty); err != nil {
		t.Fatal("test source installation:", err)
	}
	sequence := 0
	requestID := func() string { sequence++; return fmt.Sprintf("%08x-0000-4000-8000-000000000000", sequence) }
	call := func(host *host, input workspacefs.TransferInput) map[string]any {
		t.Helper()
		input.ID = transferID
		result, err := host.manager.Transfer(ctx, protocol.WorkspaceRequest{NodeID: host.node, ServiceID: id, RequestID: requestID(), Operation: "transfer." + input.Action, Args: workspacefs.Args{Transfer: &input}})
		if err != nil || !result.OK {
			t.Fatalf("transfer %s: %v %s", input.Action, err, result.Error)
		}
		return result.Data
	}
	result, err := source.manager.Workspace(ctx, protocol.WorkspaceRequest{NodeID: source.node, ServiceID: id, RequestID: requestID(), Operation: "files.write", Args: workspacefs.Args{Path: "/index.js", ContentBase64: "Y29uc29sZS5sb2coJ3RyYW5zZmVyLXRlc3QnKTtzZXRJbnRlcnZhbCgoKT0+e30sMTAwMCk7"}})
	if err != nil || !result.OK {
		t.Fatalf("test file: %v %s", err, result.Error)
	}
	result, err = source.manager.Workspace(ctx, protocol.WorkspaceRequest{NodeID: source.node, ServiceID: id, RequestID: requestID(), Operation: "files.write", Args: workspacefs.Args{Path: "/package.json", ContentBase64: base64.StdEncoding.EncodeToString([]byte(`{"name":"transfer-smoke","version":"1.0.0"}`))}})
	if err != nil || !result.OK {
		t.Fatal("test package manifest", err, result.Error)
	}
	result, err = source.manager.Workspace(ctx, protocol.WorkspaceRequest{NodeID: source.node, ServiceID: id, RequestID: requestID(), Operation: "backup.create"})
	if err != nil || !result.OK {
		t.Fatalf("test backup: %v %s", err, result.Error)
	}
	if err = source.manager.StartConfigured(ctx, p, map[string]string{}, &empty); err != nil {
		t.Fatal(err)
	}
	observed := call(source, workspacefs.TransferInput{Action: "inspect"})
	stateBytes, _ := json.Marshal(observed["state"])
	var incoming State
	if json.Unmarshal(stateBytes, &incoming) != nil {
		t.Fatal("source snapshot")
	}
	incoming.NodeID = target.node
	incoming.Configuration.NodeID = target.node
	stateBytes, _ = json.Marshal(incoming)
	call(target, workspacefs.TransferInput{Action: "prepare", State: stateBytes, CopyBackups: true})
	call(source, workspacefs.TransferInput{Action: "freeze"})
	for _, scope := range []string{"data", "backups"} {
		archive := call(source, workspacefs.TransferInput{Action: "export", Scope: scope})
		body, _ := json.Marshal(archive["backup"])
		var backup workspacefs.Backup
		if json.Unmarshal(body, &backup) != nil {
			t.Fatal("archive metadata")
		}
		for offset := int64(0); offset < backup.Bytes; {
			chunk := call(source, workspacefs.TransferInput{Action: "read", Scope: scope, Backup: &backup, Offset: offset})
			content, ok := chunk["contentBase64"].(string)
			if !ok {
				t.Fatal("chunk missing")
			}
			written := call(target, workspacefs.TransferInput{Action: "write", Scope: scope, Backup: &backup, Offset: offset, ContentBase64: content})
			offset = int64(written["offset"].(float64))
		}
		call(target, workspacefs.TransferInput{Action: "verify", Scope: scope, Backup: &backup})
		call(target, workspacefs.TransferInput{Action: "restore", Scope: scope, Backup: &backup})
	}
	call(target, workspacefs.TransferInput{Action: "adopt", Environment: map[string]string{}})
	if call(target, workspacefs.TransferInput{Action: "authorize"})["activated"] != false {
		t.Fatal("target activated before cutover")
	}
	running, err := target.run(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
	if err != nil || strings.TrimSpace(running) != "false" {
		t.Fatal("target must stay stopped")
	}
	sourceHash, err := source.run(ctx, "run", "--rm", "--network", "none", "--mount", "type=volume,source="+volumeName(id)+",target=/data,readonly", "busybox:1.37", "sha256sum", "/data/project/index.js")
	if err != nil {
		t.Fatal(err)
	}
	targetHash, err := target.run(ctx, "run", "--rm", "--network", "none", "--mount", "type=volume,source="+volumeName(id)+",target=/data,readonly", "busybox:1.37", "sha256sum", "/data/project/index.js")
	if err != nil || sourceHash != targetHash {
		t.Fatal("copied file differs")
	}
	call(target, workspacefs.TransferInput{Action: "activate"})
	if call(target, workspacefs.TransferInput{Action: "authorize"})["activated"] != true {
		t.Fatal("activation marker not confirmed")
	}
	call(source, workspacefs.TransferInput{Action: "cleanup"})
	call(target, workspacefs.TransferInput{Action: "cleanup"})
	if err = source.manager.Start(ctx, id); err == nil || err.Error() != "SERVICE_TRANSFER_ACTIVE" {
		t.Fatal("retired source can still start")
	}
	result, err = target.manager.Workspace(ctx, protocol.WorkspaceRequest{NodeID: target.node, ServiceID: id, RequestID: requestID(), Operation: "backup.list"})
	if err != nil || !result.OK {
		t.Fatal("backup volume unavailable after transfer")
	}
	rawList, _ := json.Marshal(result.Data["backups"])
	var backups []workspacefs.Backup
	if json.Unmarshal(rawList, &backups) != nil || len(backups) != 1 {
		t.Fatal("backup was not copied")
	}
	t.Log("isolated namespaces: running source -> freeze -> archive/chunk/verify/restore data and backups -> stopped destination -> preserved fenced source: PASS")
}
