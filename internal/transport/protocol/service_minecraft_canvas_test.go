package protocol

import (
	"github.com/Tyravex/agent/internal/software"
	"strings"
	"testing"
)

func TestCanvasRequiresCurrentJavaAndMemoryBeforeInstall(t *testing.T) {
	p := ServiceInstallPayloadV2{}
	runtime := "25"
	p.Catalog.RuntimeVersion = &runtime
	p.Catalog.Install.Mode = "minecraft"
	p.Resources.MemoryMB = 4096
	p.Project = ServiceGitProject{Kind: "minecraft", Subdirectory: ".", EULAAccepted: true, HostPort: 25565, JavaMajor: 25, Version: "26.3", SHA1: strings.Repeat("a", 40), URL: "https://piston-data.mojang.com/v1/objects/" + strings.Repeat("a", 40) + "/server.jar", Bytes: 100}
	p.Project.SoftwareArtifact = &software.Artifact{Engine: "canvas", GameVersion: "26.3", Version: "1070", SHA256: strings.Repeat("a", 64), Bytes: 100, URL: "https://jenkins.canvasmc.io/job/Canvas/1070/artifact/canvas-server/build/libs/canvas-build.1070.jar"}
	if err := ValidateMinecraftProject(p); err != nil {
		t.Fatal(err)
	}
	p.Resources.MemoryMB = 4095
	if ValidateMinecraftProject(p) == nil {
		t.Fatal("insufficient Canvas memory accepted")
	}
	p.Resources.MemoryMB = 4096
	p.Project.JavaMajor = 21
	runtime = "21"
	if ValidateMinecraftProject(p) == nil {
		t.Fatal("old Java accepted for Canvas")
	}
}
