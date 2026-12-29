package installation

import (
	"context"
	"github.com/Tyravex/agent/internal/games/hytale"
	"github.com/Tyravex/agent/internal/steamcmd"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDedicatedGamePortGroupsAreFixedAndDoNotPublishControl(t *testing.T) {
	for _, kind := range []string{"hytale", "steam"} {
		p := testPayload(t)
		p.Project = protocol.ServiceGitProject{Kind: kind, AppID: 294420, HostPort: 30000, Subdirectory: "."}
		bindings := runtimeBindings(p)
		if kind == "hytale" {
			if len(bindings) != 1 || bindings[0].Protocol != "udp" || bindings[0].ContainerPort != 5520 {
				t.Fatal(bindings)
			}
		} else {
			if len(bindings) != 5 {
				t.Fatal(bindings)
			}
			for _, b := range bindings {
				if b.ContainerPort == 8081 {
					t.Fatal("private telnet exposed")
				}
			}
			if bindings[4].HostPort != 30003 {
				t.Fatal(bindings)
			}
		}
	}
}
func TestGameHelperEnvironmentRejectsNewlineAndNeverPassesSecretsInArguments(t *testing.T) {
	if _, err := gameEnvironmentFile(map[string]string{"TOKEN": "secret\nINJECT=value"}); err == nil {
		t.Fatal("accepted injection")
	}
	var filename string
	m, err := NewManager("node-1", "token", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
		all := strings.Join(args, " ")
		if strings.Contains(all, "private-test-token") {
			t.Fatal("secret in CLI")
		}
		for i, arg := range args {
			if arg == "--env-file" {
				filename = args[i+1]
				data, err := os.ReadFile(filename)
				if err != nil || !strings.Contains(string(data), "private-test-token") {
					t.Fatal("missing protected environment")
				}
			}
		}
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.helperWithInputs(context.Background(), testPayload(t), "game-test", hytale.RuntimeImage, "sh", "", map[string]string{"TOKEN": "private-test-token"}, "-c", "true")
	if err != nil || filename == "" {
		t.Fatal(err)
	}
	if _, err = os.Stat(filename); !os.IsNotExist(err) {
		t.Fatal("temporary secret file retained")
	}
}
func TestNewGamesDoNotChangeValheimRuntime(t *testing.T) {
	p := testPayload(t)
	p.Project.Kind = "steam"
	p.Project.AppID = 896660
	if steamRuntimeImage(p) != steamcmd.RuntimeImage {
		t.Fatal("Valheim regression")
	}
	p.Project.Kind = "hytale"
	if steamRuntimeImage(p) != hytale.RuntimeImage {
		t.Fatal("missing Java runtime")
	}
}

func TestHytaleColdStartRequiresFreshPanelSessionButConfiguredStartWorks(t *testing.T) {
	running := false
	var calls []string
	run := func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		calls = append(calls, line)
		if strings.Contains(line, "{{json .Config.Labels}}") {
			return `{"dev.tyravex.managed":"true","dev.tyravex.service":"service-1","dev.tyravex.node":"node-1"}`, nil
		}
		if strings.Contains(line, "{{.State.Running}}") {
			if running {
				return "true", nil
			}
			return "false", nil
		}
		if strings.Contains(line, " --entrypoint du ") {
			return "12 /data", nil
		}
		if strings.HasPrefix(line, "container start ") {
			running = true
		}
		return "", nil
	}
	m, err := NewManager("node-1", "token", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	m.settleInterval = time.Millisecond
	p := testPayload(t)
	p.Egg.Key = "tyravex.hytale.vanilla"
	p.Runtime.Image = hytale.BaseImage
	p.Resources.MemoryMB = 4096
	p.Resources.DiskMB = 16384
	p.Catalog = protocol.ServiceInstallCatalog{WorkingDirectory: "/app", Install: protocol.ServiceCatalogInstall{Mode: "hytale", PackageManager: "none"}, Startup: protocol.ServiceCatalogStartup{Mode: "hytale"}}
	p.Project = protocol.ServiceGitProject{Kind: "hytale", HostPort: 5520, Subdirectory: "."}
	p.Variables = []protocol.ServiceInstallVariable{{Key: "HYTALE_PATCHLINE", Required: true}, {Key: "HYTALE_SERVER_SESSION_TOKEN"}, {Key: "HYTALE_SERVER_IDENTITY_TOKEN"}, {Key: "HYTALE_DOWNLOAD_CREDENTIALS"}}
	if err = m.setState(State{ServiceID: p.ServiceID, NodeID: p.NodeID, Ready: true, Prepared: true, DiskMB: p.Resources.DiskMB, Configuration: &p}); err != nil {
		t.Fatal(err)
	}
	if err = m.Start(context.Background(), p.ServiceID); err == nil || err.Error() != "HYTALE_SESSION_REFRESH_REQUIRED" {
		t.Fatalf("legacy start was not gated: %v", err)
	}
	values := map[string]string{"HYTALE_PATCHLINE": "release", "HYTALE_SERVER_SESSION_TOKEN": "private-session", "HYTALE_SERVER_IDENTITY_TOKEN": "private-identity"}
	if err = m.StartConfigured(context.Background(), p, values, nil); err != nil {
		t.Fatalf("authenticated start failed: %v", err)
	}
	if !running {
		t.Fatal("configured runtime was not started")
	}
	all := strings.Join(calls, "\n")
	if strings.Contains(all, "private-session") || strings.Contains(all, "private-identity") {
		t.Fatal("credentials leaked into arguments")
	}
	if !strings.Contains(all, "--restart no") {
		t.Fatal("uncontrolled cold restart can reuse expired credentials")
	}
}
