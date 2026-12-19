package installation

import (
	"context"
	"os"
	"strings"
	"testing"

	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"github.com/Tyravex/agent/internal/workspacefs"
)

func TestExtensionHelperUsesCATrustStoreOnlyForDownloads(t *testing.T) {
	for _, download := range []bool{false, true} {
		t.Run(map[bool]string{false: "local-management", true: "verified-download"}[download], func(t *testing.T) {
			p := testPayload(t)
			p.Project.Kind = "minecraft"
			p.Runtime.Image = "eclipse-temurin:21-jre"
			var invocation []string
			run := func(_ context.Context, args ...string) (string, error) {
				if len(args) > 1 && args[0] == "container" && args[1] == "run" {
					invocation = append([]string{}, args...)
					return `{"ok":true,"data":{}}`, nil
				}
				return `{}`, nil
			}
			manager, err := NewManager(p.NodeID, "isolated-test", t.TempDir(), run)
			if err != nil {
				t.Fatal(err)
			}
			helper, err := os.CreateTemp(t.TempDir(), "helper")
			if err != nil {
				t.Fatal(err)
			}
			helper.Close()
			manager.workspaceBinary = helper.Name()
			plan := &mc.ExtensionPlan{Engine: "fabric", Action: "DISABLE", Target: "mods/manual.jar"}
			if download {
				plan.Action = "INSTALL"
				plan.Target = ""
				plan.Files = []mc.ExtensionFile{{URL: "https://cdn.modrinth.com/data/p/mod.jar"}}
			}
			_, err = manager.workspaceHelper(context.Background(), p, "00000000-0000-4000-8000-000000000001", workspacefs.Request{Operation: "minecraft.extensions.apply", Args: workspacefs.Args{Tool: &mc.Input{ExtensionPlan: plan}}})
			if err != nil || len(invocation) == 0 {
				t.Fatal("helper invocation missing", err)
			}
			image, network := manager.scannerImage, "none"
			if download {
				image, network = p.Runtime.Image, "bridge"
			}
			if invocation[len(invocation)-1] != image || !strings.Contains(strings.Join(invocation, " "), "--network "+network+" ") {
				t.Fatal("incorrect trust store or network", invocation)
			}
		})
	}
}
