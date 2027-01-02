package protocol

import (
	"github.com/Tyravex/agent/internal/software"
	"strings"
	"testing"
)

func TestSpongeForgeRequiresCurrentJavaAndMemoryBeforeInstall(t *testing.T) {
	p := ServiceInstallPayloadV2{}
	runtime := "25"
	p.Catalog.RuntimeVersion = &runtime
	p.Catalog.Install.Mode = "minecraft"
	p.Resources.MemoryMB = 4096
	p.Project = ServiceGitProject{Kind: "minecraft", Subdirectory: ".", EULAAccepted: true, HostPort: 25565, JavaMajor: 25, Version: "26.4.1", SHA1: strings.Repeat("a", 40), URL: "https://piston-data.mojang.com/v1/objects/" + strings.Repeat("a", 40) + "/server.jar", Bytes: 100}
	p.Egg.Key = "tyravex.minecraft.java.spongeforge"
	p.Project.SoftwareArtifact = &software.Artifact{Engine: "spongeforge", GameVersion: "26.4.1", Version: "22.0.0-RC3130", Loader: "68.0.0", URL: "https://repo.spongepowered.org/repository/maven-releases/org/spongepowered/spongeforge/26.4.1-68.0.0-22.0.0-RC3130/spongeforge-26.4.1-68.0.0-22.0.0-RC3130-universal.jar", SHA256: "32abef5493e7799c7cd7fd8ee8b85a510706116ec4a3476a6dd462f33eeffc62", Bytes: 7346557}
	if err := ValidateMinecraftProject(p); err != nil {
		t.Fatal(err)
	}
	p.Resources.MemoryMB = 4095
	if ValidateMinecraftProject(p) == nil {
		t.Fatal("insufficient SpongeForge memory accepted")
	}
	p.Resources.MemoryMB = 4096
	p.Project.JavaMajor = 21
	runtime = "21"
	if ValidateMinecraftProject(p) == nil {
		t.Fatal("old Java accepted for SpongeForge")
	}
}
