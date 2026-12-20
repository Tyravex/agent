package installation

import (
	"context"
	"encoding/json"
	"fmt"
	dockerruntime "github.com/Tyravex/agent/internal/runtime/docker"
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Opt-in proof: actual official installers, isolated volumes, no existing node or service state.
func TestMinecraftProxiesDocker(t *testing.T) {
	if os.Getenv("TYRAVEX_MINECRAFT_PROXY_TEST") != "1" {
		t.Skip("requires disposable engine test opt-in")
	}
	var fixture struct {
		Payload   protocol.ServiceInstallPayloadV2 `json:"payload"`
		Artifacts []software.Artifact              `json:"artifacts"`
	}
	raw, err := os.ReadFile(os.Getenv("TYRAVEX_MINECRAFT_PROXY_FIXTURE"))
	if err != nil || json.Unmarshal(raw, &fixture) != nil {
		t.Fatal("public fixture required")
	}
	for _, artifact := range fixture.Artifacts {
		t.Run(artifact.Engine, func(t *testing.T) {
			if wanted := os.Getenv("TYRAVEX_MINECRAFT_PROXY_ENGINE"); wanted != "" && wanted != artifact.Engine {
				t.Skip("different selected engine")
			}
			node := fmt.Sprintf("engine-proof-%s-%d", artifact.Engine, time.Now().UnixNano())
			p := fixture.Payload
			proxyCopy := *p.Project.Proxy
			p.Project.Proxy = &proxyCopy
			p.ServiceID = node
			p.NodeID = node
			p.JobID = node
			p.Egg.Key = "tyravex.minecraft.proxy." + artifact.Engine
			p.Project.Artifact = &artifact
			p.Project.Proxy.Engine = artifact.Engine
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
						if _, err := run(ctx, remove...); err != nil {
							t.Error("owned resource cleanup failed", name)
						}
					}
				}
			})
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			manager, err := NewManager(node, "proof-key", t.TempDir(), run)
			if err != nil {
				t.Fatal(err)
			}
			host, err := dockerruntime.LocalEngineHost("")
			if err != nil {
				t.Fatal(err)
			}
			runtime, err := dockerruntime.NewRuntimeWithHost(host)
			if err != nil {
				t.Fatal(err)
			}
			manager.ConfigureConsoleInput(runtime.RunServiceInput)
			manager.workspaceBinary = os.Getenv("TYRAVEX_WORKSPACE_HELPER")
			manager.ConfigureWorkspaceRunner(run)
			manager.settleInterval = 100 * time.Millisecond
			if err := manager.Install(ctx, p, map[string]string{}); err != nil {
				diagnostic, _ := run(ctx, "container", "run", "--rm", "--network", "none", "--read-only", "--label", "dev.tyravex.node="+node, "--mount", "type=volume,source="+volumeName(node)+",target=/data,readonly", "busybox:1.37", "sh", "-c", "tail -60 /data/project/.tyravex-installer.log 2>/dev/null || true")
				t.Fatal("installation", err, diagnostic)
			}
			identity, identityErr := manager.detectSoftware(ctx, manager.states[node], "11111111-2222-3333-4444-555555555555", true)
			if identityErr != nil || !identity.OK || identity.Data["engine"] != artifact.Engine {
				t.Fatalf("engine identity: %#v %v", identity, identityErr)
			}
			{
				preflight, preflightErr := manager.readRuntimePreflight(ctx, manager.states[node], "11111111-2222-4333-8444-555555555555", false)
				if preflightErr != nil || !preflight.OK {
					t.Fatal("proxy preflight", preflightErr, preflight.Error)
				}
				if blockers, ok := preflight.Data["startBlockers"].([]any); !ok || len(blockers) != 0 {
					t.Fatal("proxy incorrectly requires game files or EULA", preflight.Data)
				}
			}
			if err := manager.StartConfigured(ctx, p, map[string]string{}, nil); err != nil {
				t.Fatal("start", err)
			}
			deadline := time.Now().Add(4 * time.Minute)
			logs := ""
			for time.Now().Before(deadline) {
				logs, _ = run(ctx, "container", "logs", containerName(node))
				if strings.Contains(logs, "Done (") || strings.Contains(logs, "Listening on") {
					break
				}
				time.Sleep(time.Second)
			}
			if !(strings.Contains(logs, "Done (") || strings.Contains(logs, "Listening on")) {
				if len(logs) > 5000 {
					logs = logs[len(logs)-5000:]
				}
				t.Fatal("server did not become ready", logs)
			}
			console, consoleErr := manager.runtimeConsole(ctx, manager.states[node], protocol.WorkspaceRequest{ServiceID: node, Operation: "runtime.input", Args: workspacefs.Args{Command: "help"}}, true)
			if consoleErr != nil || !console.OK {
				t.Fatal("proxy console stdin", consoleErr)
			}
			extensions, extensionsErr := manager.minecraftTools(ctx, manager.states[node], protocol.WorkspaceRequest{RequestID: "11111111-2222-4333-8444-555555555556", ServiceID: node, NodeID: node, Operation: "minecraft.extensions.read"}, true)
			if extensionsErr != nil || !extensions.OK || extensions.Data["detectedEngine"] != artifact.Engine {
				t.Fatalf("proxy plugin view unavailable: %v %v", extensionsErr, extensions.Error)
			}
			if err := manager.Stop(ctx, node); err != nil {
				t.Fatal("stop", err)
			}
			// Start again from the persisted recipe, not from a mutable upstream alias.
			{
				preflight, preflightErr := manager.readRuntimePreflight(ctx, manager.states[node], "11111111-2222-4333-8444-555555555555", false)
				if preflightErr != nil || !preflight.OK {
					t.Fatal("proxy preflight", preflightErr, preflight.Error)
				}
				if blockers, ok := preflight.Data["startBlockers"].([]any); !ok || len(blockers) != 0 {
					t.Fatal("proxy incorrectly requires game files or EULA", preflight.Data)
				}
			}
			if err := manager.StartConfigured(ctx, p, map[string]string{}, nil); err != nil {
				t.Fatal("restart", err)
			}
			if err := manager.Stop(ctx, node); err != nil {
				t.Fatal("second stop", err)
			}
			t.Log(artifact.Engine + " installed, listened on its assigned TCP port, stopped and started again")
		})
	}
}
