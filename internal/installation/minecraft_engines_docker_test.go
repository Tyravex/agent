package installation

import (
	"context"
	"encoding/json"
	"fmt"
	dockerRuntime "github.com/Tyravex/agent/internal/runtime/docker"
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Opt-in proof: actual official installers, isolated volumes, no existing node or service state.
func TestMinecraftEngineInstallersDocker(t *testing.T) {
	if os.Getenv("TYRAVEX_MINECRAFT_ENGINES_TEST") != "1" {
		t.Skip("requires disposable engine test opt-in")
	}
	var fixture struct {
		Payload   protocol.ServiceInstallPayloadV2 `json:"payload"`
		Artifacts []software.Artifact              `json:"artifacts"`
	}
	raw, err := os.ReadFile(os.Getenv("TYRAVEX_MINECRAFT_ENGINES_FIXTURE"))
	if err != nil || json.Unmarshal(raw, &fixture) != nil {
		t.Fatal("public fixture required")
	}
	for _, artifact := range fixture.Artifacts {
		t.Run(artifact.Engine, func(t *testing.T) {
			if wanted := os.Getenv("TYRAVEX_MINECRAFT_ENGINE"); wanted != "" && wanted != artifact.Engine {
				t.Skip("different selected engine")
			}
			node := fmt.Sprintf("engine-proof-%s-%d", artifact.Engine, time.Now().UnixNano())
			p := fixture.Payload
			p.ServiceID = node
			p.NodeID = node
			p.JobID = node
			p.Egg.Key = "tyravex.minecraft.java." + artifact.Engine
			p.Project.SoftwareArtifact = &artifact
			if artifact.Engine == "arclight" {
				profile := artifact.Loader
				p.Catalog.ProfileID = &profile
			}
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			p.Project.HostPort = listener.Addr().(*net.TCPAddr).Port
			p.Project.HostIP = "127.0.0.1"
			listener.Close()
			run := func(ctx context.Context, args ...string) (string, error) {
				out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
				if artifact.Engine == "spongeforge" && strings.Contains(strings.Join(args, " "), "--entrypoint /tyravex-helper") && (err != nil || strings.Contains(string(out), `"ok":false`)) {
					t.Log("isolated public-fixture helper diagnostic", string(out))
				}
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
			manager.workspaceBinary = os.Getenv("TYRAVEX_WORKSPACE_HELPER")
			manager.ConfigureWorkspaceRunner(run)
			manager.ConfigureConsoleInput(dockerRuntime.NewRuntime().RunServiceInput)
			manager.settleInterval = 100 * time.Millisecond
			if err := manager.Install(ctx, p, map[string]string{}); err != nil {
				diagnostic, _ := run(ctx, "container", "run", "--rm", "--network", "none", "--read-only", "--label", "dev.tyravex.node="+node, "--mount", "type=volume,source="+volumeName(node)+",target=/data,readonly", "busybox:1.37", "sh", "-c", "tail -60 /data/project/.tyravex-installer.log 2>/dev/null || true")
				t.Fatal("installation", err, diagnostic)
			}
			identity, identityErr := manager.detectSoftware(ctx, manager.states[node], "11111111-2222-3333-4444-555555555555", true)
			if identityErr != nil || !identity.OK || identity.Data["engine"] != artifact.Engine {
				t.Fatalf("engine identity: %#v %v", identity, identityErr)
			}
			if artifact.Engine == "quilt" {
				prepareQuiltAcceptance(t, ctx, node)
			}
			if artifact.Engine == "folia" {
				prepareFoliaAcceptance(t, ctx, node)
			}
			if artifact.Engine == "spigot" {
				prepareSpigotAcceptance(t, ctx, node)
			}
			if artifact.Engine == "spongeforge" {
				prepareSpongeForgeAcceptance(t, ctx, node)
			}
			if artifact.Engine == "spongevanilla" {
				prepareSpongeVanillaAcceptance(t, ctx, node)
			}
			if artifact.Engine == "canvas" {
				prepareCanvasAcceptance(t, ctx, node)
			}
			if artifact.Engine == "arclight" {
				prepareArclightAcceptance(t, ctx, node)
			}
			if err := manager.StartConfigured(ctx, p, map[string]string{}, nil); err != nil {
				t.Fatal("start", err)
			}
			deadline := time.Now().Add(4 * time.Minute)
			logs := ""
			for time.Now().Before(deadline) {
				logs, _ = run(ctx, "container", "logs", containerName(node))
				if strings.Contains(logs, "Done (") {
					break
				}
				time.Sleep(time.Second)
			}
			if !strings.Contains(logs, "Done (") {
				if len(logs) > 5000 {
					logs = logs[len(logs)-5000:]
				}
				t.Fatal("server did not become ready", logs)
			}
			if artifact.Engine == "quilt" {
				verifyQuiltAcceptance(t, ctx, node, p.Project.HostPort, false)
			}
			if artifact.Engine == "folia" {
				verifyFoliaAcceptance(t, ctx, node, p.Project.HostPort, false)
			}
			if artifact.Engine == "spigot" {
				verifySpigotAcceptance(t, ctx, node, p.Project.HostPort, false)
			}
			if artifact.Engine == "spongeforge" {
				verifySpongeForgeAcceptance(t, ctx, node, p.Project.HostPort, false)
			}
			if artifact.Engine == "spongevanilla" {
				verifySpongeVanillaAcceptance(t, ctx, node, p.Project.HostPort, false)
			}
			if artifact.Engine == "canvas" {
				verifyCanvasAcceptance(t, ctx, node, p.Project.HostPort, false)
			}
			if artifact.Engine == "arclight" {
				verifyArclightAcceptance(t, ctx, node, p.Project.HostPort, false)
			}
			if err := manager.Stop(ctx, node); err != nil {
				t.Fatal("stop", err)
			}
			if artifact.Engine == "quilt" {
				verifyQuiltNormalExit(t, ctx, node)
			}
			if artifact.Engine == "folia" {
				verifyFoliaNormalExit(t, ctx, node)
			}
			if artifact.Engine == "spigot" {
				verifySpigotNormalExit(t, ctx, node, "unless-stopped")
			}
			if artifact.Engine == "spongeforge" {
				verifySpongeForgeNormalExit(t, ctx, node)
			}
			if artifact.Engine == "spongevanilla" {
				verifySpongeVanillaNormalExit(t, ctx, node)
			}
			if artifact.Engine == "canvas" {
				verifyCanvasNormalExit(t, ctx, node)
			}
			if artifact.Engine == "arclight" {
				verifyArclightNormalExit(t, ctx, node)
			}
			// Start again from the persisted recipe, not from a mutable upstream alias.
			if err := manager.StartConfigured(ctx, p, map[string]string{}, nil); err != nil {
				t.Fatal("restart", err)
			}
			if artifact.Engine == "quilt" {
				verifyQuiltAcceptance(t, ctx, node, p.Project.HostPort, true)
			}
			if artifact.Engine == "folia" {
				verifyFoliaAcceptance(t, ctx, node, p.Project.HostPort, true)
			}
			if artifact.Engine == "spigot" {
				verifySpigotAcceptance(t, ctx, node, p.Project.HostPort, true)
			}
			if artifact.Engine == "spongeforge" {
				verifySpongeForgeAcceptance(t, ctx, node, p.Project.HostPort, true)
			}
			if artifact.Engine == "spongevanilla" {
				verifySpongeVanillaAcceptance(t, ctx, node, p.Project.HostPort, true)
			}
			if artifact.Engine == "canvas" {
				verifyCanvasAcceptance(t, ctx, node, p.Project.HostPort, true)
			}
			if artifact.Engine == "arclight" {
				verifyArclightAcceptance(t, ctx, node, p.Project.HostPort, true)
			}
			if err := manager.Stop(ctx, node); err != nil {
				t.Fatal("second stop", err)
			}
			if artifact.Engine == "quilt" {
				verifyQuiltNormalExit(t, ctx, node)
			}
			if artifact.Engine == "folia" {
				verifyFoliaNormalExit(t, ctx, node)
			}
			if artifact.Engine == "spigot" {
				verifySpigotNormalExit(t, ctx, node, "no")
			}
			if artifact.Engine == "spongeforge" {
				verifySpongeForgeNormalExit(t, ctx, node)
			}
			if artifact.Engine == "spongevanilla" {
				verifySpongeVanillaNormalExit(t, ctx, node)
			}
			if artifact.Engine == "canvas" {
				verifyCanvasNormalExit(t, ctx, node)
			}
			if artifact.Engine == "arclight" {
				verifyArclightNormalExit(t, ctx, node)
			}
			t.Log(artifact.Engine + " installed, reached Done, stopped and started again")
		})
	}
}
