package installation

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Tyravex/agent/internal/transport/protocol"
)

func legacyEggSoftwareFixture(t *testing.T, mutate func(*protocol.ServiceInstallPayloadV2)) (*Manager, State, protocol.WorkspaceRequest, *[]string) {
	t.Helper()
	legacy := testPayload(t)
	installed := copyConfiguredEggPayload(t, legacy)
	installed.Egg.ID, installed.Egg.Version = "egg-2", "1.2.0"
	if mutate != nil {
		mutate(&installed)
	}
	var calls []string
	run := func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		calls = append(calls, line)
		switch {
		case strings.Contains(line, "container ls"):
			return containerName(installed.ServiceID), nil
		case strings.Contains(line, "json .Labels") || strings.Contains(line, "json .Config.Labels"):
			return `{"dev.tyravex.managed":"true","dev.tyravex.node":"node-1","dev.tyravex.service":"service-1"}`, nil
		case strings.Contains(line, "{{.State.Running}}"):
			return "false", nil
		case strings.Contains(line, "container run"):
			return `{"ok":false,"error":"BACKUP_LIMIT_REACHED"}`, nil
		default:
			return "", nil
		}
	}
	manager, err := NewManager(installed.NodeID, "fixture-key", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	helper, err := os.CreateTemp(t.TempDir(), "helper")
	if err != nil {
		t.Fatal(err)
	}
	helper.Close()
	manager.workspaceBinary = helper.Name()
	manager.ConfigureWorkspaceRunner(run)
	state := State{ServiceID: installed.ServiceID, NodeID: installed.NodeID, Configuration: &installed, DiskMB: installed.Resources.DiskMB, Ready: true, Prepared: true, Fingerprint: strings.Repeat("d", 64)}
	if err = manager.setState(state); err != nil {
		t.Fatal(err)
	}
	request := softwareRequest(t, installed, "REINSTALL")
	request.Args.Plan.Before, err = json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	return manager, state, request, &calls
}

func TestSoftwareAcceptsLegacyBeforeDescriptorWithIdenticalRecipe(t *testing.T) {
	manager, state, request, calls := legacyEggSoftwareFixture(t, nil)
	result, err := manager.applySoftware(context.Background(), state, request)
	if err != nil || result.OK || result.Error != "SOFTWARE_BACKUP_FAILED" {
		t.Fatalf("compatible snapshot did not reach mandatory backup: %#v %v", result, err)
	}
	backupSeen := false
	for _, line := range *calls {
		if strings.Contains(line, "container run") {
			backupSeen = true
		}
		if strings.HasPrefix(line, "container rm ") || strings.HasPrefix(line, "volume rm ") {
			t.Fatal("failed backup changed runtime or volume")
		}
	}
	if !backupSeen {
		t.Fatal("backup guard was skipped")
	}
	if manager.states[state.ServiceID].SoftwarePending != "" {
		t.Fatal("failed backup left a pending mutation")
	}
	if manager.states[state.ServiceID].Configuration.Egg != state.Configuration.Egg {
		t.Fatal("legacy Before rewrote installed descriptor")
	}
}

func TestSoftwareRejectsStaleBeforeBeyondEggDescriptor(t *testing.T) {
	fixtures := []struct {
		name   string
		change func(*protocol.ServiceInstallPayloadV2)
	}{
		{"Egg key", func(p *protocol.ServiceInstallPayloadV2) { p.Egg.Key = "telegram" }},
		{"runtime", func(p *protocol.ServiceInstallPayloadV2) { p.Runtime.Image = "node:24-bookworm-slim" }},
		{"startup catalog", func(p *protocol.ServiceInstallPayloadV2) { v := "changed.js"; p.Catalog.Startup.Entrypoint = &v }},
		{"installer catalog", func(p *protocol.ServiceInstallPayloadV2) { p.Catalog.Install.PackageManager = "pnpm" }},
		{"resources", func(p *protocol.ServiceInstallPayloadV2) { p.Resources.MemoryMB = 1024 }},
		{"project", func(p *protocol.ServiceInstallPayloadV2) { p.Project.Commit = strings.Repeat("b", 40) }},
		{"variables", func(p *protocol.ServiceInstallPayloadV2) {
			p.Variables = append(p.Variables, protocol.ServiceInstallVariable{Key: "MODE", Required: false})
		}},
		{"network", func(p *protocol.ServiceInstallPayloadV2) {
			p.Network = []protocol.ServicePortBinding{{Name: "http", Protocol: "tcp", HostPort: 3800, ContainerPort: 3000}}
		}},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			manager, state, request, calls := legacyEggSoftwareFixture(t, fixture.change)
			result, err := manager.applySoftware(context.Background(), state, request)
			if err != nil || result.OK || result.Error != "SOFTWARE_CONFIG_CHANGED" || len(*calls) != 0 {
				t.Fatalf("stale snapshot reached Docker: %#v %v calls=%d", result, err, len(*calls))
			}
		})
	}
}
