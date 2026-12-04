package installation

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestSoftwareMinecraftManagedAdaptersDocker(t *testing.T) {
	if os.Getenv("TYRAVEX_SOFTWARE_MINECRAFT_TEST") != "1" {
		t.Skip("requires explicit disposable Minecraft opt-in")
	}
	var fixture struct {
		Payload   protocol.ServiceInstallPayloadV2 `json:"payload"`
		Artifacts []software.Artifact              `json:"artifacts"`
	}
	raw, err := os.ReadFile(os.Getenv("TYRAVEX_SOFTWARE_MINECRAFT_FIXTURE"))
	if err != nil || json.Unmarshal(raw, &fixture) != nil {
		t.Fatal("public Minecraft proof metadata required")
	}
	id := fmt.Sprintf("software-minecraft-proof-%d", time.Now().UnixNano())
	node := id + "-node"
	p := fixture.Payload
	p.ServiceID = id
	p.NodeID = node
	p.JobID = "minecraft-software-proof"
	p.Network = nil
	p.Variables = []protocol.ServiceInstallVariable{}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p.Project.HostPort = listener.Addr().(*net.TCPAddr).Port
	p.Project.HostIP = "127.0.0.1"
	listener.Close()
	run := func(ctx context.Context, args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		return string(out), err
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
				remove := []string{kind, "rm"}
				if kind == "container" {
					remove = append(remove, "--force")
				}
				remove = append(remove, name)
				if _, e := run(ctx, remove...); e != nil {
					t.Error("temporary Minecraft cleanup failed")
				}
			}
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	m, err := NewManager(node, "proof-key", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	m.workspaceBinary = os.Getenv("TYRAVEX_WORKSPACE_HELPER")
	m.ConfigureWorkspaceRunner(run)
	m.settleInterval = 100 * time.Millisecond
	if err = m.Install(ctx, p, map[string]string{}); err != nil {
		t.Fatal("Vanilla installation failed", err)
	}
	waitReady := func(label string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Minute)
		var logs string
		for time.Now().Before(deadline) && ctx.Err() == nil {
			logs, _ = run(ctx, "container", "logs", containerName(id))
			if strings.Contains(logs, "Done (") {
				t.Log(label + " reached Done")
				return
			}
			time.Sleep(time.Second)
		}
		if len(logs) > 4000 {
			logs = logs[len(logs)-4000:]
		}
		t.Fatalf("%s did not reach Done: %s", label, logs)
	}
	if err = m.StartConfigured(ctx, p, map[string]string{}, nil); err != nil {
		t.Fatal(err)
	}
	waitReady("Vanilla")
	if err = m.Stop(ctx, id); err != nil {
		t.Fatal(err)
	}
	probe := func(script string) string {
		t.Helper()
		out, e := run(ctx, "container", "run", "--rm", "--network", "none", "--read-only", "--label", "dev.tyravex.node="+node, "--mount", "type=volume,source="+volumeName(id)+",target=/data,volume-nocopy", "busybox:1.37", "sh", "-c", script)
		if e != nil {
			t.Fatal(e, out)
		}
		return out
	}
	probe("test -s /data/project/world/level.dat && printf preserved > /data/project/software-proof.txt")
	sequence := 100
	apply := func(action, engine, restore string, artifact *software.Artifact) string {
		t.Helper()
		sequence++
		current := *m.states[id].Configuration
		request := softwareRequest(t, current, action)
		planID := fmt.Sprintf("%08x-0000-0000-0000-000000000000", sequence)
		request.RequestID = planID
		request.Args.PlanID = planID
		request.Args.Environment = map[string]string{}
		request.Args.Plan.Artifact = artifact
		request.Args.Plan.Input.Target.Engine = engine
		request.Args.Plan.RestoreOperationID = restore
		target := current
		if restore != "" {
			journal, e := m.loadSoftware(restore, id)
			if e != nil {
				t.Fatal(e)
			}
			target = *journal.Before.Configuration
		}
		target.JobID = planID
		body, _ := json.Marshal(target)
		request.Args.Plan.Payload = body
		result, e := m.Workspace(ctx, request)
		if e != nil || !result.OK {
			t.Fatalf("%s %s failed: %#v %v", action, engine, result, e)
		}
		running, e := run(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
		if e != nil || strings.TrimSpace(running) != "false" {
			t.Fatal("software operation unexpectedly started Minecraft")
		}
		if err = m.StartConfigured(ctx, *m.states[id].Configuration, map[string]string{}, nil); err != nil {
			t.Fatal("changed Minecraft cannot start", err)
		}
		waitReady(engine)
		if err = m.Stop(ctx, id); err != nil {
			t.Fatal(err)
		}
		return planID
	}
	if len(fixture.Artifacts) != 2 {
		t.Fatal("Paper and Fabric artifacts required")
	}
	apply("CHANGE", "paper", "", &fixture.Artifacts[0])
	if probe("cat /data/project/software-proof.txt") != "preserved" {
		t.Fatal("Paper change lost data")
	}
	fabric := apply("RESET", "fabric", "", &fixture.Artifacts[1])
	if probe("if test -e /data/project/software-proof.txt; then echo old-data; fi") != "" {
		t.Fatal("Fabric reset retained old data")
	}
	apply("RESTORE", "paper", fabric, nil)
	if probe("test -s /data/project/world/level.dat && cat /data/project/software-proof.txt") != "preserved" {
		t.Fatal("Paper restore lost data")
	}
	t.Log("Managed adapters verified: Vanilla → Paper preserves files; Fabric reset starts; full restore returns to Paper and its world.")
}
