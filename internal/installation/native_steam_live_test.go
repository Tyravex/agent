package installation

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Opt-in acceptance uses the real installation manager and only its own labeled resources.
func TestNativeSteamLiveRecipe(t *testing.T) {
	key := os.Getenv("TYRAVEX_NATIVE_STEAM_LIVE")
	if key == "" {
		t.Skip("set TYRAVEX_NATIVE_STEAM_LIVE to a built-in Egg key")
	}
	recipe, ok := steamgames.Lookup(key)
	if !ok {
		t.Fatal("unknown native recipe")
	}
	id := fmt.Sprintf("egg-live-%d", time.Now().UnixNano())
	node := "egg-expansion-test-node"
	budget, err := strconv.ParseUint(os.Getenv("TYRAVEX_GAME_TEST_DOWNLOAD_BUDGET"), 10, 64)
	if err != nil || budget < 1 {
		t.Fatal("explicit download budget required")
	}
	var mu sync.Mutex
	measured := map[string]uint64{}
	run := func(ctx context.Context, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "docker", args...)
		var name string
		if len(args) > 1 && args[0] == "container" && args[1] == "run" {
			for i, arg := range args {
				if arg == "--name" && i+1 < len(args) {
					name = args[i+1]
				}
			}
		}
		done := make(chan struct{})
		if name != "" {
			go func() {
				ticker := time.NewTicker(2 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-done:
						return
					case <-ticker.C:
						sampleCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
						sample, e := exec.CommandContext(sampleCtx, "docker", "exec", name, "cat", "/sys/class/net/eth0/statistics/rx_bytes").Output()
						cancel()
						if e != nil {
							continue
						}
						count, e := strconv.ParseUint(strings.TrimSpace(string(sample)), 10, 64)
						if e != nil {
							continue
						}
						mu.Lock()
						if count > measured[name] {
							measured[name] = count
						}
						total := uint64(0)
						for _, v := range measured {
							total += v
						}
						mu.Unlock()
						if total >= budget {
							_ = exec.Command("docker", "rm", "--force", name).Run()
						}
					}
				}
			}()
		}
		output, e := cmd.CombinedOutput()
		close(done)
		if e != nil {
			t.Logf("Docker operation %s failed: %s", args[0], string(output))
		}
		return string(output), e
	}
	manager, err := NewManager(node, "isolated-test-token", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for _, kind := range []string{"container", "volume"} {
			name := containerName(id)
			if kind == "volume" {
				name = volumeName(id)
			}
			raw, e := exec.CommandContext(cleanup, "docker", kind, "inspect", name).Output()
			if e != nil {
				continue
			}
			var objects []struct {
				Labels map[string]string
				Config struct{ Labels map[string]string }
			}
			if json.Unmarshal(raw, &objects) != nil || len(objects) != 1 {
				t.Error("cannot verify test resource ownership")
				continue
			}
			labels := objects[0].Labels
			if kind == "container" {
				labels = objects[0].Config.Labels
			}
			if labels["dev.tyravex.service"] != id || labels["dev.tyravex.node"] != node {
				t.Error("test cleanup ownership mismatch")
				continue
			}
			args := []string{kind, "rm"}
			if kind == "container" {
				args = append(args, "--force")
			}
			args = append(args, name)
			if out, e := exec.CommandContext(cleanup, "docker", args...).CombinedOutput(); e != nil {
				t.Errorf("test cleanup failed: %v %s", e, out)
			}
		}
		mu.Lock()
		total := uint64(0)
		for _, v := range measured {
			total += v
		}
		mu.Unlock()
		t.Logf("NATIVE_STEAM_DOWNLOAD_BYTES=%d", total)
	})
	entry := recipe.Binary
	payload := protocol.ServiceInstallPayloadV2{FormatVersion: 2, ServiceID: id, JobID: "job-native-live", NodeID: node, Egg: protocol.ServiceInstallEgg{ID: "egg-test", Key: key, Version: "1.0.0"}, Resources: protocol.ServiceInstallResources{MemoryMB: recipe.MemoryMB, CPUPercent: 100, DiskMB: recipe.DiskMB}, Catalog: protocol.ServiceInstallCatalog{WorkingDirectory: "/app", Install: protocol.ServiceCatalogInstall{Mode: "steamcmd", PackageManager: "none"}, Startup: protocol.ServiceCatalogStartup{Mode: "steam-game", Entrypoint: &entry}}, Project: protocol.ServiceGitProject{Kind: "steam", AppID: recipe.AppID, HostPort: 32170, HostIP: "127.0.0.1", Subdirectory: "."}, DiskPolicy: "MONITORED_STOP", Variables: []protocol.ServiceInstallVariable{}}
	payload.Runtime.Image = steamgames.BaseImage
	values := map[string]string{}
	for _, field := range recipe.Variables {
		payload.Variables = append(payload.Variables, protocol.ServiceInstallVariable{Key: field.Name, Required: false})
	}
	if err := manager.Install(ctx, payload, values); err != nil {
		t.Fatalf("actual installation failed: %v", err)
	}
	if err := manager.observeStart(ctx, id); err != nil {
		output, _ := run(ctx, "logs", "--tail", "100", containerName(id))
		t.Fatalf("actual start failed: %v\n%s", err, output)
	}
	deadline := time.Now().Add(4 * time.Minute)
	ready := false
	for time.Now().Before(deadline) {
		output, _ := run(ctx, "logs", "--tail", "200", containerName(id))
		if strings.Contains(output, recipe.ReadyPattern) {
			ready = true
			break
		}
		running, _ := run(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
		if strings.TrimSpace(running) != "true" {
			t.Fatalf("server exited before readiness: %s", output)
		}
		time.Sleep(2 * time.Second)
	}
	if !ready {
		output, _ := run(ctx, "logs", "--tail", "100", containerName(id))
		t.Fatalf("native server readiness timeout: %s", output)
	}
	ports, verified, _ := manager.inspectRuntimeNetwork(ctx, id)
	if !verified || len(ports) != len(recipe.Ports) {
		t.Fatalf("port inspection failed: %v", ports)
	}
	for _, port := range ports {
		if !port.BindMatches || port.ContainerPort != port.HostPort {
			t.Fatalf("incorrect port publication: %+v", port)
		}
	}
	if err := manager.Stop(ctx, id); err != nil {
		t.Fatalf("graceful stop failed: %v", err)
	}
	if err := manager.observeStart(ctx, id); err != nil {
		output, _ := run(ctx, "logs", "--tail", "100", containerName(id))
		t.Fatalf("restart after stop failed: %v\n%s", err, output)
	}
	if err := manager.Stop(ctx, id); err != nil {
		t.Fatalf("final graceful stop failed: %v", err)
	}
	t.Log("NATIVE_STEAM_LIVE_OK " + recipe.ID)
}
