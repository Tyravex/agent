package installation

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Tyravex/agent/internal/transport/protocol"
)

// Opt-in proof uses only uniquely labeled disposable resources, never the panel database.
func TestMinecraftDockerRecovery(t *testing.T) {
	if os.Getenv("TYRAVEX_MINECRAFT_DOCKER_TEST") != "1" {
		t.Skip("requires explicitly enabled disposable Docker proof")
	}
	var payload protocol.ServiceInstallPayloadV2
	data, err := os.ReadFile(os.Getenv("TYRAVEX_MINECRAFT_TEST_PROJECT"))
	if err != nil || json.Unmarshal(data, &payload) != nil {
		t.Fatal("invalid public test recipe")
	}
	id := make([]byte, 8)
	if _, err = rand.Read(id); err != nil {
		t.Fatal(err)
	}
	marker := hex.EncodeToString(id)
	payload.ServiceID, payload.NodeID, payload.JobID = "minecraft-proof-"+marker, "proof-node-"+marker, "proof-first-"+marker
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	payload.Project.HostPort = listener.Addr().(*net.TCPAddr).Port
	payload.Project.HostIP = "127.0.0.1"
	payload.Network = nil
	_ = listener.Close()
	payload.Variables = []protocol.ServiceInstallVariable{}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	runDocker := func(ctx context.Context, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "docker", args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			message := stderr.String()
			if len(message) > 1500 {
				message = message[:1500]
			}
			t.Logf("Disposable Docker step failed: %s", message)
			return "", errors.New("disposable Docker operation failed")
		}
		return stdout.String(), nil
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		containers, _ := runDocker(cleanup, "container", "ls", "--all", "--filter", "label=dev.tyravex.node="+payload.NodeID, "--format", "{{.Names}}")
		for _, name := range strings.Fields(containers) {
			_, _ = runDocker(cleanup, "container", "rm", "--force", name)
		}
		labels, inspectErr := runDocker(cleanup, "volume", "inspect", "--format", "{{json .Labels}}", volumeName(payload.ServiceID))
		var values map[string]string
		if inspectErr == nil && json.Unmarshal([]byte(labels), &values) == nil && values["dev.tyravex.node"] == payload.NodeID && values["dev.tyravex.service"] == payload.ServiceID {
			if _, removeErr := runDocker(cleanup, "volume", "rm", volumeName(payload.ServiceID)); removeErr != nil {
				t.Error("temporary volume cleanup failed")
			}
		}
	})
	injected := false
	runner := func(ctx context.Context, args ...string) (string, error) {
		if !injected && strings.Contains(strings.Join(args, " "), "--entrypoint chown") {
			injected = true
			return "", errors.New("simulated interrupted preparation")
		}
		return runDocker(ctx, args...)
	}
	m, err := NewManager(payload.NodeID, "disposable-test-key", t.TempDir(), runner)
	if err != nil {
		t.Fatal(err)
	}
	m.workspaceBinary = os.Getenv("TYRAVEX_MINECRAFT_TEST_HELPER")
	if !m.WorkspaceEnabled() {
		t.Fatal("Linux workspace helper is required")
	}
	if err = m.Install(ctx, payload, map[string]string{}); !errors.Is(err, protocol.InstallPreparationFailed) {
		t.Fatalf("expected interrupted first attempt: %v", err)
	}
	probe := func(script string, readonly bool) (string, error) {
		mount := "type=volume,source=" + volumeName(payload.ServiceID) + ",target=/data,volume-nocopy"
		if readonly {
			mount += ",readonly"
		}
		return runDocker(ctx, "container", "run", "--rm", "--pull=never", "--network", "none", "--read-only", "--label", "dev.tyravex.node="+payload.NodeID, "--mount", mount, "busybox:1.37", "sh", "-c", script)
	}
	if _, err = probe("printf 'keep-test-data' > /data/recovery-proof.txt", false); err != nil {
		t.Fatal(err)
	}
	payload.JobID = "proof-blocked-" + marker
	if err = m.Install(ctx, payload, map[string]string{}); !errors.Is(err, protocol.InstallVolumeNotEmpty) {
		t.Fatalf("nonempty volume was not protected: %v", err)
	}
	if preserved, err := probe("cat /data/recovery-proof.txt", true); err != nil || preserved != "keep-test-data" {
		t.Fatal("test data changed during rejected retry")
	}
	if _, err = probe("rm /data/recovery-proof.txt", false); err != nil {
		t.Fatal(err)
	}
	payload.JobID = "proof-retry-" + marker
	if err = m.Install(ctx, payload, map[string]string{}); err != nil {
		t.Fatalf("recovery failed: %v", err)
	}
	if !m.states[payload.ServiceID].Ready {
		t.Fatal("successful state was not persisted")
	}
	if running, err := runDocker(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(payload.ServiceID)); err != nil || strings.TrimSpace(running) != "false" {
		t.Fatal("Minecraft must remain stopped after installation")
	}
	if _, err = probe("test -s /data/project/server.jar && test -s /data/project/eula.txt && test -s /data/project/server.properties", true); err != nil {
		t.Fatal("Minecraft artifacts missing")
	}
	if os.Getenv("TYRAVEX_MINECRAFT_NATIVE_TEST") == "1" {
		waitReady := func(since time.Time) {
			deadline := time.Now().Add(3 * time.Minute)
			for time.Now().Before(deadline) && ctx.Err() == nil {
				logs, e := runDocker(ctx, "container", "logs", "--since", since.UTC().Format(time.RFC3339Nano), containerName(payload.ServiceID))
				if e != nil {
					t.Fatal(e)
				}
				if strings.Contains(logs, "Failed to load native library") || strings.Contains(logs, "failed to map segment") || strings.Contains(logs, "Native code support is not enabled") {
					t.Fatal("native runtime setup failed", logs)
				}
				if strings.Contains(logs, "Done (") {
					return
				}
				time.Sleep(time.Second)
			}
			t.Fatal("Minecraft did not reach Done")
		}
		started := time.Now()
		if err = m.StartConfigured(ctx, payload, map[string]string{}, nil); err != nil {
			t.Fatal(err)
		}
		waitReady(started)
		maps, e := runDocker(ctx, "container", "exec", containerName(payload.ServiceID), "sh", "-c", "grep /run/tyravex-native /proc/1/maps")
		if e != nil || !strings.Contains(maps, "jna") {
			t.Fatal("JNA was not mapped from the dedicated native directory")
		}
		if err = m.Stop(ctx, payload.ServiceID); err != nil {
			t.Fatal(err)
		}
		if _, err = probe("test -s /data/project/world/level.dat && printf world-preserved > /data/project/world/native-proof.txt", false); err != nil {
			t.Fatal(err)
		}
		started = time.Now()
		if err = m.StartConfigured(ctx, payload, map[string]string{}, nil); err != nil {
			t.Fatal(err)
		}
		waitReady(started)
		if err = m.Stop(ctx, payload.ServiceID); err != nil {
			t.Fatal(err)
		}
		if proof, e := probe("cat /data/project/world/native-proof.txt", true); e != nil || proof != "world-preserved" {
			t.Fatal("world changed during runtime replacement")
		}
		t.Log("Native runtime proof: Done twice; JNA mapped from executable tmpfs; world preserved")
	}
	t.Log(fmt.Sprintf("Disposable Minecraft recovery complete: %s; application remains stopped", marker))
}
