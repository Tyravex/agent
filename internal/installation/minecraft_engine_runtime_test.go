package installation

import (
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"slices"
	"testing"
)

func TestModernMinecraftLoaderRuntimeArguments(t *testing.T) {
	project := protocol.ServiceGitProject{JavaMajor: 21, SoftwareArtifact: &software.Artifact{Engine: "forge", GameVersion: "1.21.1", Version: "52.1.0"}}
	args := minecraftProjectArguments(project)
	if slices.Contains(args, "-jar") || !slices.Contains(args, "@libraries/net/minecraftforge/forge/1.21.1-52.1.0/unix_args.txt") || args[len(args)-1] != "nogui" {
		t.Fatalf("unexpected Forge args %#v", args)
	}
	project.JavaMajor = 25
	project.SoftwareArtifact = &software.Artifact{Engine: "neoforge", GameVersion: "26.3", Version: "26.3.0.119"}
	args = minecraftProjectArguments(project)
	if !slices.Contains(args, "--enable-native-access=ALL-UNNAMED") || !slices.Contains(args, "@libraries/net/neoforged/neoforge/26.3.0.119/unix_args.txt") {
		t.Fatal("modern Java launcher policy")
	}
	project.SoftwareArtifact = &software.Artifact{Engine: "spigot"}
	if !slices.Contains(minecraftProjectArguments(project), "server.jar") {
		t.Fatal("Spigot JAR launcher")
	}
}
