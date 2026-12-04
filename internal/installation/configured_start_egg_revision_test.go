package installation

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Tyravex/agent/internal/transport/protocol"
)

func copyConfiguredEggPayload(t *testing.T, payload protocol.ServiceInstallPayloadV2) protocol.ServiceInstallPayloadV2 {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var copied protocol.ServiceInstallPayloadV2
	if err = json.Unmarshal(encoded, &copied); err != nil {
		t.Fatal(err)
	}
	return copied
}

func configuredEggManager(t *testing.T, payload protocol.ServiceInstallPayloadV2) (*Manager, *[][]string) {
	t.Helper()
	var calls [][]string
	manager, err := NewManager(payload.NodeID, "fixture-node-token", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
		calls = append(calls, append([]string(nil), args...))
		line := strings.Join(args, " ")
		switch {
		case strings.Contains(line, "{{json .Config.Labels}}"):
			labels, _ := json.Marshal(map[string]string{"dev.tyravex.managed": "true", "dev.tyravex.service": payload.ServiceID, "dev.tyravex.node": payload.NodeID})
			return string(labels), nil
		case strings.Contains(line, "{{.State.Running}}"):
			return "true", nil
		case strings.Contains(line, "--entrypoint du"):
			return "1 /data", nil
		default:
			return "", nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	manager.settleInterval = time.Millisecond
	manager.workspaceBinary = ""
	state := State{ServiceID: payload.ServiceID, NodeID: payload.NodeID, Ready: true, Prepared: true, Configuration: &payload, DiskMB: payload.Resources.DiskMB, Fingerprint: strings.Repeat("d", 64)}
	if err = manager.setState(state); err != nil {
		t.Fatal(err)
	}
	return manager, &calls
}

func TestConfiguredStartAcceptsCompatibleEggDescriptorRevision(t *testing.T) {
	for _, change := range []struct {
		name    string
		id      string
		version string
	}{
		{"new id", "egg-2", "1.0.0"},
		{"new version", "egg-1", "1.2.0"},
		{"new id and version", "egg-2", "1.2.0"},
	} {
		t.Run(change.name, func(t *testing.T) {
			original := testPayload(t)
			manager, calls := configuredEggManager(t, original)
			fingerprint := manager.states[original.ServiceID].Fingerprint
			next := copyConfiguredEggPayload(t, original)
			next.JobID = "next-start-job"
			next.Egg.ID, next.Egg.Version = change.id, change.version
			if err := manager.StartConfigured(context.Background(), next, map[string]string{"TOKEN": "fixture-value"}, nil); err != nil {
				t.Fatalf("metadata-only update rejected: %v", err)
			}
			current := manager.states[original.ServiceID]
			if current.Configuration.Egg != next.Egg || !current.Prepared || !current.Ready {
				t.Fatal("new Egg descriptor was not persisted")
			}
			if current.Fingerprint != fingerprint {
				t.Fatal("existing installation fingerprint changed")
			}
			persisted, err := manager.store.loadAll(original.NodeID)
			if err != nil || persisted[original.ServiceID].Configuration.Egg != next.Egg || persisted[original.ServiceID].Fingerprint != fingerprint {
				t.Fatal("descriptor and fingerprint did not survive reload", err)
			}
			created, started := false, false
			for _, args := range *calls {
				line := strings.Join(args, " ")
				if len(args) > 1 && args[0] == "container" && args[1] == "create" {
					created = true
					found := false
					for index, arg := range args {
						if arg == "--label" && index+1 < len(args) && args[index+1] == "dev.tyravex.fingerprint="+fingerprint {
							found = true
						}
					}
					if !found {
						t.Fatal("container fingerprint label diverged from state")
					}
				}
				if line == "container start "+containerName(next.ServiceID) {
					started = true
				}
				if strings.HasPrefix(line, "volume ") || strings.HasPrefix(line, "image pull ") || strings.Contains(line, "-dependencies") || strings.Contains(line, "fixture-value") {
					t.Fatal("metadata update changed data/dependencies or exposed environment")
				}
			}
			if !created || !started {
				t.Fatal("configured runtime was not started")
			}
			if original.Egg.ID != "egg-1" || original.Egg.Version != "1.0.0" {
				t.Fatal("comparison mutated the original descriptor")
			}
		})
	}
}

func TestConfiguredStartRejectsRecipeDriftWithEggDescriptorRevision(t *testing.T) {
	cases := []struct {
		name   string
		change func(*protocol.ServiceInstallPayloadV2)
	}{
		{"Egg key", func(p *protocol.ServiceInstallPayloadV2) { p.Egg.Key = "telegram" }},
		{"runtime image", func(p *protocol.ServiceInstallPayloadV2) { p.Runtime.Image = "node:24-bookworm-slim" }},
		{"startup", func(p *protocol.ServiceInstallPayloadV2) {
			value := "changed.js"
			p.Catalog.Startup.Entrypoint = &value
		}},
		{"installer", func(p *protocol.ServiceInstallPayloadV2) { p.Catalog.Install.PackageManager = "pnpm" }},
		{"catalog profile", func(p *protocol.ServiceInstallPayloadV2) { value := "different-profile"; p.Catalog.ProfileID = &value }},
		{"catalog runtime version", func(p *protocol.ServiceInstallPayloadV2) { value := "24"; p.Catalog.RuntimeVersion = &value }},
		{"memory", func(p *protocol.ServiceInstallPayloadV2) { p.Resources.MemoryMB = 1024 }},
		{"cpu", func(p *protocol.ServiceInstallPayloadV2) { p.Resources.CPUPercent = 50 }},
		{"disk", func(p *protocol.ServiceInstallPayloadV2) { p.Resources.DiskMB = 2048 }},
		{"pinned Git revision", func(p *protocol.ServiceInstallPayloadV2) { p.Project.Commit = strings.Repeat("b", 40) }},
	}
	for _, fixture := range cases {
		t.Run(fixture.name, func(t *testing.T) {
			original := testPayload(t)
			manager, calls := configuredEggManager(t, original)
			next := copyConfiguredEggPayload(t, original)
			next.JobID = "next-start-job"
			next.Egg.ID = "egg-2"
			next.Egg.Version = "1.2.0"
			fixture.change(&next)
			if err := protocol.ValidateServiceInstallPayloadV2(next); err != nil {
				t.Fatalf("fixture must be valid before comparison: %v", err)
			}
			if err := manager.StartConfigured(context.Background(), next, map[string]string{"TOKEN": "fixture-value"}, nil); err == nil {
				t.Fatal("stale recipe accepted")
			}
			if len(*calls) != 0 {
				t.Fatal("stale recipe reached Docker")
			}
			if manager.states[original.ServiceID].Configuration.Egg != original.Egg || !manager.states[original.ServiceID].Prepared {
				t.Fatal("rejected recipe changed installed state")
			}
		})
	}
}
