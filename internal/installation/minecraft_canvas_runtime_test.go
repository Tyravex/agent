package installation

import (
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"slices"
	"testing"
)

func TestCanvasVectorModuleIsFixedBeforeJar(t *testing.T) {
	p := protocol.ServiceGitProject{JavaMajor: 25, SoftwareArtifact: &software.Artifact{Engine: "canvas"}}
	args := minecraftProjectArguments(p)
	if !slices.Contains(args, "--add-modules=jdk.incubator.vector") || slices.Index(args, "--add-modules=jdk.incubator.vector") > slices.Index(args, "-jar") {
		t.Fatal("Canvas vector module missing")
	}
	p.SoftwareArtifact.Engine = "paper"
	if slices.Contains(minecraftProjectArguments(p), "--add-modules=jdk.incubator.vector") {
		t.Fatal("Canvas arguments leaked into another engine")
	}
}
