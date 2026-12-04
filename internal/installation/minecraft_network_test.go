package installation

import (
	"context"
	"encoding/json"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMinecraftLifecycleNormalizesNetworkBeforeStart(t *testing.T) {
	for _, operation := range []string{"start", "restart", "blocked"} {
		t.Run(operation, func(t *testing.T) {
			p := testPayload(t)
			p.Project.Kind = "minecraft"
			p.Project.HostPort = 25570
			var calls []string
			seenPolicy := false
			run := func(_ context.Context, args ...string) (string, error) {
				line := strings.Join(args, " ")
				calls = append(calls, line)
				if strings.Contains(line, "{{json .Config.Labels}}") {
					return `{"dev.tyravex.managed":"true","dev.tyravex.service":"service-1","dev.tyravex.node":"node-1"}`, nil
				}
				if strings.Contains(line, "{{.State.Running}}") {
					return "false", nil
				}
				if strings.Contains(line, "--entrypoint du") {
					return "64 /data", nil
				}
				if strings.Contains(line, "--entrypoint /tyravex-helper") {
					for _, arg := range args {
						if strings.HasPrefix(arg, "type=bind,source=") && strings.HasSuffix(arg, ",target=/request,readonly") {
							directory := strings.TrimSuffix(strings.TrimPrefix(arg, "type=bind,source="), ",target=/request,readonly")
							data, err := os.ReadFile(filepath.Join(directory, "request.json"))
							if err != nil {
								t.Fatal(err)
							}
							var request workspacefs.Request
							if err = json.Unmarshal(data, &request); err != nil {
								t.Fatal(err)
							}
							if !request.ManagedMinecraft || request.Operation != "minecraft.network.prepare" {
								t.Fatal("missing trusted network preparation")
							}
							seenPolicy = true
						}
					}
					if operation == "blocked" {
						return `{"ok":true,"data":{"startBlockers":["MINECRAFT_EULA_REQUIRED"]}}`, nil
					}
					return `{"ok":true,"data":{"startBlockers":[]}}`, nil
				}
				return "", nil
			}
			m, err := NewManager(p.NodeID, "fixture-key", t.TempDir(), run)
			if err != nil {
				t.Fatal(err)
			}
			helper := filepath.Join(t.TempDir(), "workspace-helper")
			if err = os.WriteFile(helper, []byte("fixture"), 0600); err != nil {
				t.Fatal(err)
			}
			m.workspaceBinary = helper
			if err = m.setState(State{NodeID: p.NodeID, ServiceID: p.ServiceID, Configuration: &p, Ready: true, Prepared: true, DiskMB: 1024}); err != nil {
				t.Fatal(err)
			}
			if operation == "restart" {
				err = m.Restart(context.Background(), p.ServiceID)
			} else {
				err = m.Start(context.Background(), p.ServiceID)
			}
			if !seenPolicy {
				t.Fatal("start bypassed network preparation")
			}
			all := strings.Join(calls, "\n")
			start := strings.Index(all, "container start ")
			helperIndex := strings.Index(all, "--entrypoint /tyravex-helper")
			if operation == "blocked" {
				if err == nil || start >= 0 {
					t.Fatal("started despite failed preflight")
				}
			} else if err != nil || start < helperIndex {
				t.Fatal("started before network preparation", err)
			}
			if operation == "restart" && (strings.Index(all, "container stop ") > helperIndex || strings.Contains(all, "container restart ")) {
				t.Fatal("restart bypassed stopped preparation")
			}
		})
	}
}
