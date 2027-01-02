package protocol

import (
	"github.com/Tyravex/agent/internal/software"
	"strings"
	"testing"
)

func TestSpongeVanillaRequiresCurrentJavaAndMemoryBeforeInstall(t *testing.T) {
	p := ServiceInstallPayloadV2{}
	runtime := "25"
	p.Catalog.RuntimeVersion = &runtime
	p.Catalog.Install.Mode = "minecraft"
	p.Resources.MemoryMB = 2048
	p.Project = ServiceGitProject{Kind: "minecraft", Subdirectory: ".", EULAAccepted: true, HostPort: 25565, JavaMajor: 25, Version: "26.4.1", SHA1: strings.Repeat("a", 40), URL: "https://piston-data.mojang.com/v1/objects/" + strings.Repeat("a", 40) + "/server.jar", Bytes: 100}
	p.Egg.Key = "tyravex.minecraft.java.spongevanilla"
	p.Project.SoftwareArtifact = &software.Artifact{Engine: "spongevanilla", GameVersion: "26.4.1", Version: "22.0.0-RC3130", URL: "https://repo.spongepowered.org/repository/maven-releases/org/spongepowered/spongevanilla/26.4.1-22.0.0-RC3130/spongevanilla-26.4.1-22.0.0-RC3130-universal.jar", SHA256: "6816f88155bed1e70d703200a979653f2571c645a099d2ee709bef4838c5f486", Bytes: 8617018}
	if err := ValidateMinecraftProject(p); err != nil {
		t.Fatal(err)
	}
	p.Resources.MemoryMB = 2047
	if ValidateMinecraftProject(p) == nil {
		t.Fatal("insufficient SpongeVanilla memory accepted")
	}
	p.Resources.MemoryMB = 2048
	p.Project.JavaMajor = 21
	runtime = "21"
	if ValidateMinecraftProject(p) == nil {
		t.Fatal("old Java accepted for SpongeVanilla")
	}
}
