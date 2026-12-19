package installation

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
)

// This opt-in proof uses only a uniquely labelled fixture volume, never a hosted service.
func TestMinecraftExtensionManagementWithVerifiedBackupsDocker(t *testing.T) {
	if os.Getenv("TYRAVEX_EXTENSION_TEST") != "1" {
		t.Skip("requires explicit disposable Docker opt-in")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	id := fmt.Sprintf("extension-proof-%d", time.Now().UnixNano())
	node := id + "-node"
	run := func(ctx context.Context, args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, "docker", args...).Output()
		return string(out), err
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		names, err := run(cleanup, "volume", "ls", "--filter", "label=dev.tyravex.node="+node, "--format", "{{.Name}}")
		if err != nil {
			t.Error(err)
			return
		}
		for _, name := range strings.Fields(names) {
			if _, err = run(cleanup, "volume", "rm", name); err != nil {
				t.Error("own fixture cleanup", err)
			}
		}
	})
	p := testPayload(t)
	p.ServiceID = id
	p.NodeID = node
	p.JobID = id
	p.Project.Kind = "minecraft"
	p.Runtime.Image = "eclipse-temurin:21-jre"
	p.Resources.DiskMB = 256
	m, err := NewManager(node, "isolated-extension-proof", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	m.workspaceBinary = os.Getenv("TYRAVEX_WORKSPACE_HELPER")
	m.ConfigureWorkspaceRunner(run)
	if !m.WorkspaceEnabled() {
		t.Fatal("matching Linux helper required")
	}
	create := append([]string{"volume", "create"}, m.labels(id)...)
	create = append(create, volumeName(id))
	if _, err = run(ctx, create...); err != nil {
		t.Fatal(err)
	}
	seed := t.TempDir()
	var jar bytes.Buffer
	archive := zip.NewWriter(&jar)
	entry, _ := archive.Create("net/fabricmc/loader/Main.class")
	_, _ = entry.Write([]byte("fixture metadata only"))
	_ = archive.Close()
	for name, data := range map[string][]byte{"server.jar": jar.Bytes(), "manual.jar": jar.Bytes(), "server.properties": []byte("motd=Preserved\nserver-port=25565\n")} {
		if err = os.WriteFile(filepath.Join(seed, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	seedArgs := append([]string{"run", "--rm", "--network", "none"}, m.labels(id)...)
	seedArgs = append(seedArgs, "--mount", "type=volume,source="+volumeName(id)+",target=/data", "--mount", "type=bind,source="+seed+",target=/seed,readonly", m.scannerImage, "sh", "-c", "mkdir -p /data/project/mods && cp /seed/server.jar /seed/server.properties /data/project/ && cp /seed/manual.jar /data/project/mods/manual.jar")
	if _, err = run(ctx, seedArgs...); err != nil {
		t.Fatal("seed", err)
	}
	state := State{ServiceID: id, NodeID: node, Configuration: &p, Ready: true, DiskMB: 256}
	if err = m.setState(state); err != nil {
		t.Fatal(err)
	}
	sequence := 0
	call := func(operation string, input *mc.Input, running bool) protocol.WorkspaceResult {
		t.Helper()
		sequence++
		request := protocol.WorkspaceRequest{NodeID: node, ServiceID: id, RequestID: fmt.Sprintf("%08x-0000-4000-8000-000000000001", sequence), Operation: operation, Args: workspacefs.Args{Tool: input}}
		result, e := m.minecraftTools(ctx, m.states[id], request, running)
		if e != nil {
			t.Fatal(e)
		}
		return result
	}
	read := func() map[string]any {
		t.Helper()
		result := call("minecraft.extensions.read", nil, false)
		if !result.OK {
			t.Fatal(result.Error)
		}
		return result.Data
	}
	snapshot := read()
	if snapshot["detectedEngine"] != "fabric" || snapshot["running"] != false {
		t.Fatal("metadata missing", snapshot)
	}
	// Exercise a real HTTPS artifact only when explicitly requested by the operator.
	if os.Getenv("TYRAVEX_EXTENSION_CATALOG_DOWNLOAD") == "1" {
		req, e := http.NewRequestWithContext(ctx, "GET", "https://api.modrinth.com/v2/project/P7dR8mSH/version?loaders=%5B%22fabric%22%5D&game_versions=%5B%221.21.1%22%5D", nil)
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("User-Agent", "Tyravex-Agent-Extension-Proof/1")
		response, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		if response.StatusCode != 200 {
			response.Body.Close()
			t.Fatal("public catalog status", response.StatusCode)
		}
		var versions []struct {
			ID        string `json:"id"`
			ProjectID string `json:"project_id"`
			Files     []struct {
				Filename string `json:"filename"`
				URL      string `json:"url"`
				Size     int64  `json:"size"`
				Hashes   struct {
					SHA512 string `json:"sha512"`
				} `json:"hashes"`
			} `json:"files"`
		}
		e = json.NewDecoder(io.LimitReader(response.Body, 1048576)).Decode(&versions)
		response.Body.Close()
		if e != nil || len(versions) == 0 || len(versions[0].Files) == 0 {
			t.Fatal("public artifact metadata missing", e)
		}
		metadata := versions[0]
		artifact := metadata.Files[0]
		entry := mc.ExtensionFile{ProjectID: metadata.ProjectID, VersionID: metadata.ID, Filename: artifact.Filename, Kind: "mod", URL: artifact.URL, Size: artifact.Size, SHA512: artifact.Hashes.SHA512}
		installed := call("minecraft.extensions.apply", &mc.Input{Revision: snapshot["revision"].(string), ExtensionPlan: &mc.ExtensionPlan{Engine: "fabric", GameVersion: "1.21.1", Files: []mc.ExtensionFile{entry}}}, false)
		if !installed.OK {
			t.Fatal("real artifact installation failed", installed.Error)
		}
		current := read()
		target := "mods/" + entry.Filename
		removed := call("minecraft.extensions.apply", &mc.Input{Revision: current["revision"].(string), ExtensionPlan: &mc.ExtensionPlan{Engine: "fabric", Action: "REMOVE", Target: target, Remove: []string{target}}}, false)
		if !removed.OK {
			t.Fatal("real artifact cleanup failed", removed.Error)
		}
		t.Log("public Fabric API artifact downloaded over HTTPS, verified, installed and removed on the disposable volume")
	}
	historyBefore := len(read()["history"].([]any))

	for _, action := range []string{"DISABLE", "ENABLE", "REMOVE"} {
		snapshot = read()
		target := "mods/manual.jar"
		if action == "ENABLE" {
			target += ".disabled"
		}
		plan := &mc.ExtensionPlan{Engine: "fabric", GameVersion: "1.21.1", Action: action, Target: target, Remove: []string{}}
		if action == "REMOVE" {
			plan.Remove = []string{target}
		}
		input := &mc.Input{Revision: snapshot["revision"].(string), ExtensionPlan: plan}
		denied := call("minecraft.extensions.apply", input, true)
		if denied.Error != "MC_STOP_REQUIRED" {
			t.Fatal("live edit accepted", denied)
		}
		result := call("minecraft.extensions.apply", input, false)
		if !result.OK || result.Data["backupId"] == "" || result.Data["backupId"] == nil {
			t.Fatal("unprotected edit", result)
		}
		backupID := result.Data["backupId"].(string)
		verified, e := m.workspaceHelper(ctx, p, fmt.Sprintf("%08x-0000-4000-8000-000000000002", sequence), workspacefs.Request{Operation: "backup.verify", MaxBytes: 256 * 1048576, Args: workspacefs.Args{BackupID: backupID}})
		if e != nil || !verified.OK {
			t.Fatal("backup invalid", e, verified.Error)
		}
	}
	final := read()
	raw, _ := json.Marshal(final["localFiles"])
	if string(raw) != "[]" {
		t.Fatal("file was not removed", string(raw))
	}
	history, _ := json.Marshal(final["history"])
	var entries []map[string]any
	_ = json.Unmarshal(history, &entries)
	if len(entries) != historyBefore+3 {
		t.Fatal("history incomplete")
	}
	// The helper sees the same property file after every extension operation.
	result, e := m.workspaceHelper(ctx, p, "ffffffff-0000-4000-8000-000000000001", workspacefs.Request{Operation: "files.read", Args: workspacefs.Args{Path: "/server.properties"}, ProjectDirectory: "."})
	if e != nil || !result.OK {
		t.Fatal("properties missing", e, result.Error)
	}
	t.Log("Linux helper: JAR detection, manual disable/enable/remove, stopped-server guard, three verified backups and operation history passed")
}
