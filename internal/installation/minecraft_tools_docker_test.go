package installation

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestMinecraftToolsWithRealPrivateRCONAndWorldBackupsDocker(t *testing.T) {
	if os.Getenv("TYRAVEX_MINECRAFT_TOOLS_TEST") != "1" {
		t.Skip("requires explicit disposable Minecraft opt-in")
	}
	var fixture struct {
		Payload protocol.ServiceInstallPayloadV2 `json:"payload"`
	}
	raw, e := os.ReadFile(os.Getenv("TYRAVEX_SOFTWARE_MINECRAFT_FIXTURE"))
	if e != nil || json.Unmarshal(raw, &fixture) != nil {
		t.Fatal("public fixture required", e)
	}
	id := fmt.Sprintf("mc-tools-proof-%d", time.Now().UnixNano())
	node := id + "-node"
	p := fixture.Payload
	p.ServiceID = id
	p.NodeID = node
	p.JobID = id
	p.Network = nil
	p.Variables = []protocol.ServiceInstallVariable{}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	p.Project.HostPort = listener.Addr().(*net.TCPAddr).Port
	p.Project.HostIP = "127.0.0.1"
	listener.Close()
	run := func(ctx context.Context, args ...string) (string, error) {
		data, e := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		return string(data), e
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		for _, kind := range []string{"container", "volume"} {
			args := []string{kind, "ls", "--filter", "label=dev.tyravex.node=" + node, "--format", "{{.Name}}"}
			if kind == "container" {
				args = []string{kind, "ls", "--all", "--filter", "label=dev.tyravex.node=" + node, "--format", "{{.Names}}"}
			}
			names, _ := run(ctx, args...)
			for _, name := range strings.Fields(names) {
				remove := []string{kind, "rm"}
				if kind == "container" {
					remove = append(remove, "--force")
				}
				remove = append(remove, name)
				if out, e := run(ctx, remove...); e != nil {
					t.Error("own test cleanup failed", out)
				}
			}
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	m, e := NewManager(node, "test-only", t.TempDir(), run)
	if e != nil {
		t.Fatal(e)
	}
	m.workspaceBinary = os.Getenv("TYRAVEX_WORKSPACE_HELPER")
	m.ConfigureWorkspaceRunner(run)
	m.settleInterval = 100 * time.Millisecond
	if e = m.Install(ctx, p, map[string]string{}); e != nil {
		t.Fatal("install", e)
	}
	// A test-only cached identity makes moderation independent of external profile API latency.
	cache := []byte(`[{"name":"ProofPlayer","uuid":"00000000-0000-4000-8000-000000000001","expiresOn":"2099-01-01 00:00:00 +0000"}]`)
	cached, err := m.Workspace(ctx, protocol.WorkspaceRequest{NodeID: node, ServiceID: id, RequestID: "40000000-0000-4000-8000-000000000001", Operation: "files.write", Args: workspacefs.Args{Path: "/usercache.json", ContentBase64: base64.StdEncoding.EncodeToString(cache)}})
	if err != nil || !cached.OK {
		t.Fatal("test identity fixture", cached, err)
	}
	sequence := 0
	request := func(operation string, input *mc.Input) protocol.WorkspaceResult {
		t.Helper()
		sequence++
		result, err := m.Workspace(ctx, protocol.WorkspaceRequest{NodeID: node, ServiceID: id, RequestID: fmt.Sprintf("%08x-0000-4000-8000-000000000000", sequence), Operation: "minecraft." + operation, Args: workspacefs.Args{Tool: input}})
		if err != nil {
			t.Fatal(operation, err)
		}
		return result
	}
	read := func(view string) map[string]any {
		t.Helper()
		r := request(view+".read", nil)
		if !r.OK {
			t.Fatal(view, r.Error)
		}
		return r.Data
	}
	mutate := func(op string, input *mc.Input) map[string]any {
		t.Helper()
		r := request(op, input)
		if !r.OK {
			t.Fatal(op, r.Error)
		}
		return r.Data
	}
	start := func() {
		t.Helper()
		startedAt := time.Now().UTC().Format(time.RFC3339Nano)
		if e = m.StartConfigured(ctx, *m.states[id].Configuration, map[string]string{}, nil); e != nil {
			t.Fatal(e)
		}
		deadline := time.Now().Add(3 * time.Minute)
		for time.Now().Before(deadline) {
			logs, _ := run(ctx, "container", "logs", "--since", startedAt, containerName(id))
			if strings.Contains(logs, "Done (") {
				return
			}
			time.Sleep(time.Second)
		}
		t.Fatal("Minecraft did not become ready")
	}
	// Generate an actual level before exercising the world manager.
	start()
	if e = m.Stop(ctx, id); e != nil {
		t.Fatal(e)
	}
	config := read("config")
	mutate("config.save", &mc.Input{Revision: config["revision"].(string), Values: map[string]string{"motd": "§aTyravex test\nZażółć", "view-distance": "2", "simulation-distance": "2"}})
	config = read("config")
	yes := true
	mutate("controls.save", &mc.Input{Revision: config["revision"].(string), Enabled: &yes})
	start()
	status := read("status")
	if status["state"] != "online" || status["online"] != float64(0) {
		t.Fatal("invalid live player count", status)
	}
	diagnostics := read("diagnostics")
	deadline := time.Now().Add(45 * time.Second)
	for diagnostics["controlsConnected"] != true && time.Now().Before(deadline) {
		time.Sleep(time.Second)
		diagnostics = read("diagnostics")
	}
	if diagnostics["controlsConnected"] != true {
		logs, _ := run(ctx, "container", "logs", "--tail", "35", containerName(id))
		t.Log(logs)
		t.Fatal("private RCON unavailable", diagnostics)
	}
	denied := request("config.save", &mc.Input{Revision: config["revision"].(string), Values: map[string]string{"motd": "unsafe live write"}})
	if denied.Error != "MC_STOP_REQUIRED" {
		t.Fatal("running write accepted", denied)
	}
	players := read("players")
	reply := mutate("player.action", &mc.Input{Revision: players["revision"].(string), Name: "ProofPlayer", Action: "whitelist-add"})
	if reply["commandAccepted"] != true || reply["confirmed"] != true || !strings.Contains(fmt.Sprint(reply["reply"]), "whitelist") {
		t.Fatal("player action not acknowledged", reply)
	}
	if e = m.Stop(ctx, id); e != nil {
		t.Fatal(e)
	}
	worlds := read("worlds")
	mutate("world.clone", &mc.Input{Revision: worlds["revision"].(string), Name: "world", Target: "world-copy"})
	worlds = read("worlds")
	deleted := mutate("world.delete", &mc.Input{Revision: worlds["revision"].(string), Name: "world-copy"})
	if deleted["backupId"] == "" {
		t.Fatal("destructive world action lacked verified backup")
	}
	worlds = read("worlds")
	mutate("world.create", &mc.Input{Revision: worlds["revision"].(string), Name: "next-world", Seed: "42"})
	worlds = read("worlds")
	activated := mutate("world.activate", &mc.Input{Revision: worlds["revision"].(string), Name: "next-world"})
	if activated["backupId"] == "" {
		t.Fatal("activation lacked backup")
	}
	worlds = read("worlds")
	export := mutate("world.export", &mc.Input{Revision: worlds["revision"].(string), Name: "world"})
	if !strings.HasPrefix(fmt.Sprint(export["downloadPath"]), "/.tyravex-world-exports/") {
		t.Fatal("export missing")
	}
	ports, e := run(ctx, "container", "inspect", "--format", "{{json .HostConfig.PortBindings}}", containerName(id))
	if e != nil || strings.Contains(ports, "25575") {
		t.Fatal("private RCON was published", ports, e)
	}
	t.Log("Vanilla: private RCON, verified player count, moderation, live-write protection, world clone/delete/activation with backups, ZIP export and unpublished RCON port passed")
}
