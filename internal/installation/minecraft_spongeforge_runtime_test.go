package installation

import (
	"context"
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpongeForgeOwnsConsoleAndSerializationGuardsBeforeLoaderArguments(t *testing.T) {
	artifact, loader := software.SpongeForgeArtifacts()
	project := protocol.ServiceGitProject{JavaMajor: 25, SoftwareArtifact: &artifact}
	args := strings.Join(minecraftProjectArguments(project), " ")
	for _, flag := range []string{"-Dterminal.jline=false", "-Dterminal.ansi=false", "-Djdk.serialFilter=!com.google.common.collect.**;*"} {
		if !strings.Contains(args, flag) || strings.Index(args, flag) > strings.Index(args, "@libraries/") {
			t.Fatal(args)
		}
	}
	expected := "libraries/net/minecraftforge/forge/" + loader.GameVersion + "-" + loader.Version + "/unix_args.txt"
	if artifact.ArgumentsFile() != expected {
		t.Fatal(artifact.ArgumentsFile())
	}
	artifact.Engine = "forge"
	if strings.Contains(strings.Join(minecraftProjectArguments(project), " "), "jdk.serialFilter") {
		t.Fatal("SpongeForge policy leaked into another engine")
	}
}

// Capture the real helper command rather than duplicating its capability predicate.
func TestSpongeForgeInstallerDropsIdentityWithoutElevatingRuntimeOrReads(t *testing.T) {
	for _, operation := range []string{"minecraft.install", "software.stage", "files.list"} {
		t.Run(operation, func(t *testing.T) {
			var captured []string
			run := func(_ context.Context, args ...string) (string, error) {
				if len(args) > 1 && args[0] == "container" && args[1] == "run" {
					captured = append([]string{}, args...)
					return `{"ok":true}`, nil
				}
				return "{}", nil
			}
			manager, err := NewManager("spongeforge-fixture", "fixture-key", t.TempDir(), run)
			if err != nil {
				t.Fatal(err)
			}
			manager.workspaceBinary = filepath.Join(t.TempDir(), "helper")
			if err = os.WriteFile(manager.workspaceBinary, []byte("fixture"), 0600); err != nil {
				t.Fatal(err)
			}
			artifact, _ := software.SpongeForgeArtifacts()
			payload := protocol.ServiceInstallPayloadV2{ServiceID: "spongeforge-fixture"}
			payload.Runtime.Image = "eclipse-temurin:25-jre"
			_, err = manager.workspaceHelper(context.Background(), payload, "11111111-2222-3333-4444-555555555555", workspacefs.Request{Operation: operation, SoftwareArtifact: &artifact})
			if err != nil {
				t.Fatal(err)
			}
			args := strings.Join(captured, " ")
			for _, capability := range []string{"SETUID", "SETGID", "FOWNER"} {
				if strings.Contains(args, "--cap-add "+capability) != (operation != "files.list") {
					t.Fatal("wrong helper capability", operation, capability, args)
				}
			}
			if !strings.Contains(args, "--cap-drop ALL") || !strings.Contains(args, "no-new-privileges:true") || !strings.Contains(args, "--read-only") {
				t.Fatal("helper isolation weakened", args)
			}
		})
	}
}
