package installation

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tyravex/agent/internal/transport/protocol"
)

func recoveryPayload(t *testing.T) protocol.ServiceInstallPayloadV2 {
	p := testPayload(t)
	p.Resources.MemoryMB, p.Resources.DiskMB = 2048, 4096
	p.Variables = []protocol.ServiceInstallVariable{}
	p.Runtime.Image = "eclipse-temurin:21-jre"
	version, entry := "21", "server.jar"
	p.Catalog.Install = protocol.ServiceCatalogInstall{Mode: "minecraft", PackageManager: "none"}
	p.Catalog.Startup = protocol.ServiceCatalogStartup{Mode: "java-jar", Entrypoint: &entry}
	p.Catalog.RuntimeVersion = &version
	p.Project = protocol.ServiceGitProject{Kind: "minecraft", Subdirectory: ".", Version: "1.21.4", URL: "https://piston-data.mojang.com/v1/objects/" + strings.Repeat("a", 40) + "/server.jar", SHA1: strings.Repeat("a", 40), Bytes: 1024, JavaMajor: 21, HostPort: 25565, EULAAccepted: true}
	return p
}

type recoveryDocker struct {
	volume, failPrepare            bool
	contents, volumeNode, attached string
	failScan                       bool
	calls                          []string
}

func (d *recoveryDocker) run(_ context.Context, args ...string) (string, error) {
	line := strings.Join(args, " ")
	d.calls = append(d.calls, line)
	switch {
	case strings.HasPrefix(line, "volume ls"):
		if d.volume {
			return "tyravex-data-service-1", nil
		}
	case strings.HasPrefix(line, "volume create"):
		d.volume = true
	case strings.HasPrefix(line, "volume inspect"):
		return `{"dev.tyravex.managed":"true","dev.tyravex.service":"service-1","dev.tyravex.node":"` + d.volumeNode + `"}`, nil
	case strings.HasPrefix(line, "container ls") && strings.Contains(line, "volume="):
		return d.attached, nil
	case strings.Contains(line, "--entrypoint find"):
		if !strings.Contains(line, "target=/data,readonly,volume-nocopy") || !strings.Contains(line, "--network none") {
			return "", errors.New("unsafe scan")
		}
		if d.failScan {
			return "", errors.New("unavailable")
		}
		return d.contents, nil
	case strings.Contains(line, "--entrypoint chown") && d.failPrepare:
		return "", errors.New("private Docker error must not be exposed")
	case strings.Contains(line, "--entrypoint /tyravex-helper"):
		return `{"ok":true,"data":{"installed":true}}`, nil
	case strings.Contains(line, "{{json .Config.Labels}}"):
		return `{"dev.tyravex.managed":"true","dev.tyravex.service":"service-1","dev.tyravex.node":"node-1"}`, nil
	case strings.Contains(line, "--entrypoint du"):
		return "64 /data", nil
	}
	return "", nil
}

func interruptedMinecraft(t *testing.T) (*Manager, *recoveryDocker, protocol.ServiceInstallPayloadV2) {
	t.Helper()
	d := &recoveryDocker{failPrepare: true, volumeNode: "node-1"}
	m, err := NewManager("node-1", "test-key", t.TempDir(), d.run)
	if err != nil {
		t.Fatal(err)
	}
	m.workspaceBinary = filepath.Join(t.TempDir(), "workspace-helper")
	if err = os.WriteFile(m.workspaceBinary, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	p := recoveryPayload(t)
	if err = m.Install(context.Background(), p, map[string]string{}); !errors.Is(err, protocol.InstallPreparationFailed) {
		t.Fatalf("expected failed initial preparation: %v", err)
	}
	if !d.volume || m.states[p.ServiceID].Ready {
		t.Fatal("failed installation state was not preserved")
	}
	d.failPrepare = false
	d.calls = nil
	return m, d, p
}

func TestMinecraftRetryReusesOnlyOwnedEmptyVolume(t *testing.T) {
	m, d, p := interruptedMinecraft(t)
	p.JobID = "retry-job"
	if err := m.Install(context.Background(), p, map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if !m.states[p.ServiceID].Ready {
		t.Fatal("recovery did not finish installation")
	}
	for _, line := range d.calls {
		if strings.HasPrefix(line, "volume create") || strings.HasPrefix(line, "volume rm") || strings.HasPrefix(line, "container start") {
			t.Fatalf("unexpected recovery mutation: %s", line)
		}
	}
}

func TestMinecraftRetryPreservesUnsafeOrNonemptyVolumes(t *testing.T) {
	for _, scenario := range []string{"files", "directory", "foreign-owner", "attached", "unknown-state", "completed-state", "unreadable", "changed-config"} {
		t.Run(scenario, func(t *testing.T) {
			m, d, p := interruptedMinecraft(t)
			expected := protocol.InstallReconciliationRequired
			switch scenario {
			case "files":
				d.contents = "/data/server.jar"
				expected = protocol.InstallVolumeNotEmpty
			case "directory":
				d.contents = "/data/world"
				expected = protocol.InstallVolumeNotEmpty
			case "foreign-owner":
				d.volumeNode = "another-node"
				expected = protocol.InstallOwnershipMismatch
			case "attached":
				d.attached = "another-container"
			case "unknown-state":
				delete(m.states, p.ServiceID)
			case "completed-state":
				state := m.states[p.ServiceID]
				state.Ready = true
				m.states[p.ServiceID] = state
			case "unreadable":
				d.failScan = true
			case "changed-config":
				p.Resources.DiskMB++
				expected = protocol.InstallConfigurationChanged
			}
			before, err := os.ReadFile(filepath.Join(m.store.directory, p.ServiceID+".json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = m.Install(context.Background(), p, map[string]string{}); !errors.Is(err, expected) {
				t.Fatalf("expected %s, got %v", expected, err)
			}
			after, err := os.ReadFile(filepath.Join(m.store.directory, p.ServiceID+".json"))
			if err != nil || string(before) != string(after) {
				t.Fatal("blocked recovery modified persisted state")
			}
			for _, line := range d.calls {
				if strings.HasPrefix(line, "volume create") || strings.HasPrefix(line, "volume rm") || strings.Contains(line, "--entrypoint chown") || strings.HasPrefix(line, "container create") {
					t.Fatalf("unsafe mutation: %s", line)
				}
			}
		})
	}
}
