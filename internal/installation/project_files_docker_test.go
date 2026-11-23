package installation

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestFilesDockerSmoke(t *testing.T) {
	if os.Getenv("TYRAVEX_PROJECT_FILES_SMOKE") != "1" {
		t.Skip("explicit Docker smoke-test opt-in required")
	}
	id := fmt.Sprintf("files-smoke-%d", time.Now().UnixNano())
	nodeID := "files-smoke-node"
	run := func(ctx context.Context, args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, "docker", args...).Output()
		return string(out), err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		labels, err := run(ctx, "container", "inspect", "--format", "{{json .Config.Labels}}", containerName(id))
		var values map[string]string
		if err == nil && json.Unmarshal([]byte(labels), &values) == nil && values["dev.tyravex.service"] == id && values["dev.tyravex.node"] == nodeID {
			if _, err = run(ctx, "container", "rm", "--force", containerName(id)); err != nil {
				t.Error("smoke container cleanup failed")
			}
		}
		labels, err = run(ctx, "volume", "inspect", "--format", "{{json .Labels}}", volumeName(id))
		values = nil
		if err == nil && json.Unmarshal([]byte(labels), &values) == nil && values["dev.tyravex.service"] == id && values["dev.tyravex.node"] == nodeID {
			if _, err = run(ctx, "volume", "rm", volumeName(id)); err != nil {
				t.Error("smoke volume cleanup failed")
			}
		}
	}()
	p := testPayload(t)
	p.ServiceID = id
	p.NodeID = nodeID
	p.JobID = "files-smoke-job"
	p.Variables = []protocol.ServiceInstallVariable{}
	p.Resources.MemoryMB = 256
	p.Resources.DiskMB = 256
	p.Resources.CPUPercent = 50
	p.Catalog.Startup.Mode = "npm-start"
	p.Catalog.Startup.Entrypoint = nil
	content := map[string]string{"index.js": "console.log('files-smoke-ready');setInterval(()=>{},1000);", "package.json": `{"name":"files-smoke","version":"1.0.0","scripts":{"start":"node index.js"}}`}
	bundle := protocol.ProjectFilesBundle{BundleID: "12345678-1234-1234-1234-123456789abc"}
	var total int64
	for path, body := range content {
		sum := sha256.Sum256([]byte(body))
		bundle.Files = append(bundle.Files, protocol.ProjectFile{Path: path, Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:]), ContentBase64: base64.StdEncoding.EncodeToString([]byte(body))})
		total += int64(len(body))
	}
	sort.Slice(bundle.Files, func(i, j int) bool { return bundle.Files[i].Path < bundle.Files[j].Path })
	digest := sha256.New()
	for _, file := range bundle.Files {
		fmt.Fprintf(digest, "%s\x00%d\x00%s\n", file.Path, file.Size, file.SHA256)
	}
	bundle.SHA256 = hex.EncodeToString(digest.Sum(nil))
	p.Project = protocol.ServiceGitProject{Kind: "files", BundleID: bundle.BundleID, SHA256: bundle.SHA256, FileCount: len(bundle.Files), TotalBytes: total, Subdirectory: "."}
	manager, err := NewManager(nodeID, "smoke-test-local-key", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	empty := protocol.ProjectFilesBundle{BundleID: "00000000-0000-0000-0000-000000000000", SHA256: fmt.Sprintf("%x", sha256.Sum256(nil)), Files: []protocol.ProjectFile{}}
	initial := p
	initial.Project = protocol.ServiceGitProject{Kind: "files", BundleID: empty.BundleID, SHA256: empty.SHA256, Subdirectory: "."}
	t.Log("installing an empty environment without Git or application files")
	if err = manager.InstallFiles(ctx, initial, map[string]string{}, &empty); err != nil {
		t.Fatal(err)
	}
	running, err := run(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
	if err != nil || strings.TrimSpace(running) != "false" {
		t.Fatal("installation started an application")
	}
	if !manager.states[id].Ready {
		t.Fatal("empty environment was not marked installed")
	}
	if err = manager.StartConfigured(ctx, initial, map[string]string{}, &empty); err == nil || !strings.Contains(err.Error(), "PROJECT_FILES_REQUIRED") {
		t.Fatal("empty application start was accepted")
	}
	// Reload state to exercise later upload after an Agent restart.
	manager, err = NewManager(nodeID, "smoke-test-local-key", manager.store.directory, run)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("applying later uploads and preparing dependencies at first start")
	if err = manager.StartConfigured(ctx, p, map[string]string{}, &bundle); err != nil {
		t.Fatal(err)
	}
	out, err := run(ctx, "container", "exec", containerName(id), "node", "-e", `const fs=require('fs');if(!fs.existsSync('index.js')||fs.existsSync('.git'))process.exit(1);console.log('files-installed-without-git')`)
	if err != nil || !strings.Contains(out, "files-installed-without-git") {
		t.Fatal("uploaded files were not installed correctly")
	}
	if err = manager.Stop(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err = manager.StartConfigured(ctx, p, map[string]string{}, &bundle); err != nil {
		t.Fatal(err)
	}
	if err = manager.Kill(ctx, id); err != nil {
		t.Fatal(err)
	}
	stopped, err := run(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
	if err != nil || strings.TrimSpace(stopped) != "false" {
		t.Fatal("force stop did not stop the process")
	}
	if err = manager.StartConfigured(ctx, p, map[string]string{}, &bundle); err != nil {
		t.Fatal("force stop prevented restart with existing data")
	}
	t.Log("uploaded files installed; start/stop/kill verified; cleaning isolated runtime")
}
