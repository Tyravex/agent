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
	"testing"
	"time"
)

// Every resource has a unique test node label; existing service volumes are never mounted.
func TestDeduplicatedBackupsDocker(t *testing.T) {
	if os.Getenv("TYRAVEX_BACKUP_DOCKER_TEST") != "1" {
		t.Skip("requires isolated Docker opt-in")
	}
	id := fmt.Sprintf("backup-proof-%d", time.Now().UnixNano())
	node := id
	run := func(ctx context.Context, args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, "docker", args...).Output()
		return string(out), err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	m, err := NewManager(node, "synthetic-backup-test", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	m.workspaceBinary = os.Getenv("TYRAVEX_WORKSPACE_HELPER")
	m.ConfigureWorkspaceRunner(run)
	m.ConfigureBackups("restic", os.Getenv("TYRAVEX_RESTIC_HELPER"))
	if !m.WorkspaceEnabled() || m.backupResticBinary == "" {
		t.Fatal("matching Linux helpers required")
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		for _, resource := range []struct{ kind, name, format string }{{"container", containerName(id), "{{json .Config.Labels}}"}, {"volume", volumeName(id), "{{json .Labels}}"}, {"volume", "tyravex-backups-" + id, "{{json .Labels}}"}} {
			raw, e := run(cleanup, resource.kind, "inspect", "--format", resource.format, resource.name)
			var labels map[string]string
			if e == nil && json.Unmarshal([]byte(raw), &labels) == nil && labels["dev.tyravex.node"] == node && labels["dev.tyravex.service"] == id {
				args := []string{resource.kind, "rm"}
				if resource.kind == "container" {
					args = append(args, "--force")
				}
				args = append(args, resource.name)
				if _, e = run(cleanup, args...); e != nil {
					t.Error("isolated backup resource cleanup failed")
				}
			}
		}
	})
	args := append([]string{"volume", "create"}, m.labels(id)...)
	args = append(args, volumeName(id))
	if _, err = run(ctx, args...); err != nil {
		t.Fatal(err)
	}
	if _, err = run(ctx, "run", "--rm", "--label", "dev.tyravex.node="+node, "--mount", "type=volume,source="+volumeName(id)+",target=/data", "busybox:1.37", "sh", "-c", "mkdir /data/project && dd if=/dev/urandom of=/data/project/world.bin bs=1048576 count=6 2>/dev/null"); err != nil {
		t.Fatal(err)
	}
	args = append([]string{"container", "create", "--name", containerName(id)}, m.labels(id)...)
	args = append(args, "--mount", "type=volume,source="+volumeName(id)+",target=/data", "busybox:1.37", "sleep", "infinity")
	if _, err = run(ctx, args...); err != nil {
		t.Fatal(err)
	}
	p := testPayload(t)
	p.NodeID, p.ServiceID = node, id
	p.Project = protocol.ServiceGitProject{Kind: "files", Subdirectory: "."}
	p.Resources.MemoryMB = 256
	p.Resources.CPUPercent = 100
	p.Resources.DiskMB = 64
	m.states[id] = State{ServiceID: id, NodeID: node, Ready: true, DiskMB: 64, Configuration: &p}
	sequence := 0
	invoke := func(operation string, args workspacefs.Args) map[string]any {
		t.Helper()
		sequence++
		result, e := m.Workspace(ctx, protocol.WorkspaceRequest{NodeID: node, ServiceID: id, RequestID: fmt.Sprintf("%08x-0000-0000-0000-000000000000", sequence), Operation: operation, Args: args})
		if e != nil || !result.OK {
			t.Fatalf("%s: %v %s", operation, e, result.Error)
		}
		return result.Data
	}
	decode := func(data any) workspacefs.Backup {
		t.Helper()
		raw, _ := json.Marshal(data)
		var entry workspacefs.Backup
		if json.Unmarshal(raw, &entry) != nil {
			t.Fatal("invalid backup result")
		}
		return entry
	}
	first := decode(invoke("backup.create", workspacefs.Args{})["backup"])
	second := decode(invoke("backup.create", workspacefs.Args{})["backup"])
	if first.Provider != "restic" || second.AddedBytes >= first.AddedBytes/5 {
		t.Fatal("Docker helper did not deduplicate")
	}
	read := invoke("files.read", workspacefs.Args{Path: "/world.bin"})
	digest := read["sha256"].(string)
	invoke("files.write", workspacefs.Args{Path: "/world.bin", ExpectedHash: digest, ContentBase64: base64.StdEncoding.EncodeToString([]byte("changed"))})
	invoke("backup.restore", workspacefs.Args{BackupID: first.ID})
	if invoke("files.read", workspacefs.Args{Path: "/world.bin"})["sha256"] != digest {
		t.Fatal("Docker restore changed file content")
	}
	invoke("backup.remove", workspacefs.Args{BackupID: first.ID})
	invoke("backup.prune", workspacefs.Args{})
	invoke("backup.check", workspacefs.Args{})
	listing := invoke("backup.list", workspacefs.Args{})
	t.Logf("first=%d bytes, duplicate=%d bytes; storage=%v", first.AddedBytes, second.AddedBytes, listing["storage"])
}
