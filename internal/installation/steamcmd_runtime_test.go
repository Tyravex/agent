package installation

import (
	"context"
	"github.com/Tyravex/agent/internal/steamcmd"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"strings"
	"testing"
)

func TestValheimInstallerPortsAndSecretArguments(t *testing.T) {
	var calls []string
	run := func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		calls = append(calls, line)
		if strings.HasPrefix(line, "info ") {
			return "linux/x86_64", nil
		}
		if strings.HasPrefix(line, "image inspect") {
			return "valheim-v1", nil
		}
		if strings.Contains(line, " --entrypoint du ") {
			return "12 /data", nil
		}
		return "", nil
	}
	m, err := NewManager("node-1", "token", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	p := testPayload(t)
	p.Egg.Key = "tyravex.valheim.vanilla"
	p.Runtime.Image = steamcmd.BaseImage
	p.Resources.MemoryMB = 4096
	p.Resources.DiskMB = 10240
	p.Catalog = protocol.ServiceInstallCatalog{WorkingDirectory: "/app", Install: protocol.ServiceCatalogInstall{Mode: "steamcmd", PackageManager: "none"}, Startup: protocol.ServiceCatalogStartup{Mode: "valheim"}}
	p.Project = protocol.ServiceGitProject{Kind: "steam", AppID: 896660, HostPort: 2456, Subdirectory: "."}
	p.Variables = []protocol.ServiceInstallVariable{{Key: "VALHEIM_NAME", Required: true}, {Key: "VALHEIM_WORLD", Required: true}, {Key: "VALHEIM_PASSWORD", Required: true}}
	if err = m.Install(context.Background(), p, map[string]string{"VALHEIM_NAME": "Friends", "VALHEIM_WORLD": "world", "VALHEIM_PASSWORD": "unique-private-value"}); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(calls, "\n")
	for _, required := range []string{"+app_update 896660", "0.0.0.0:2456:2456/udp", "0.0.0.0:2457:2457/udp", "--stop-signal SIGINT", "--stop-timeout 120", steamcmd.RuntimeImage} {
		if !strings.Contains(all, required) {
			t.Fatalf("missing %s", required)
		}
	}
	if strings.Contains(all, "unique-private-value") {
		t.Fatal("secret leaked into Docker CLI")
	}
	if m.stopTimeout(p.ServiceID) != "120" {
		t.Fatal("missing graceful stop timeout")
	}
}
