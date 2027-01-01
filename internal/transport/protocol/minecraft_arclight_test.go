package protocol

import (
	"encoding/json"
	"github.com/Tyravex/agent/internal/software"
	"os"
	"strings"
	"testing"
)

func TestArclightProfileJavaMemoryAndIdentityValidation(t *testing.T) {
	var recipe struct {
		Profiles []struct{ Artifact software.Artifact }
	}
	raw, err := os.ReadFile("../../software/recipes/arclight.json")
	if err != nil || json.Unmarshal(raw, &recipe) != nil {
		t.Fatal("reviewed recipe required", err)
	}
	command, err := DecodeServiceInstallCommandV2([]byte(validInstallV2JSON()))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range recipe.Profiles {
		p := command.Parameters
		version, entry, profile := "21", "server.jar", row.Artifact.Loader
		p.Egg.Key = "tyravex.minecraft.java.arclight"
		p.Resources.MemoryMB = 4096
		p.Catalog.Install = ServiceCatalogInstall{Mode: "minecraft", PackageManager: "none"}
		p.Catalog.Startup = ServiceCatalogStartup{Mode: "java-jar", Entrypoint: &entry}
		p.Catalog.RuntimeVersion = &version
		p.Catalog.ProfileID = &profile
		p.Project = ServiceGitProject{Kind: "minecraft", Subdirectory: ".", Version: "1.21.1", URL: "https://piston-data.mojang.com/v1/objects/" + strings.Repeat("a", 40) + "/server.jar", SHA1: strings.Repeat("a", 40), Bytes: 1024, JavaMajor: 21, HostPort: 25565, EULAAccepted: true, SoftwareArtifact: &row.Artifact}
		if err := ValidateServiceInstallPayloadV2(p); err != nil {
			t.Fatal(err)
		}
		for _, change := range []func(*ServiceInstallPayloadV2){func(p *ServiceInstallPayloadV2) { p.Catalog.ProfileID = nil }, func(p *ServiceInstallPayloadV2) { v := "forge"; p.Catalog.ProfileID = &v }, func(p *ServiceInstallPayloadV2) { p.Resources.MemoryMB = 4095 }, func(p *ServiceInstallPayloadV2) { p.Project.JavaMajor = 25 }, func(p *ServiceInstallPayloadV2) { p.Egg.Key = "tyravex.minecraft.java.fabric" }} {
			invalid := p
			change(&invalid)
			if ValidateServiceInstallPayloadV2(invalid) == nil {
				t.Fatal("invalid hybrid dispatch accepted")
			}
		}
	}
}
