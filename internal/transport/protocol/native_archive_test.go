package protocol

import (
	"github.com/Tyravex/agent/internal/games/nativearchive"
	"testing"
)

func TestNativeArchiveProjectContract(t *testing.T) {
	command, err := DecodeServiceInstallCommandV2([]byte(validInstallV2JSON()))
	if err != nil {
		t.Fatal(err)
	}
	p := command.Parameters
	recipe, _ := nativearchive.Lookup("tyravex.assaultcube.vanilla")
	entry := recipe.Binary
	p.Egg.Key = recipe.EggKey
	p.Runtime.Image = nativearchive.BaseImage
	p.Resources.MemoryMB = recipe.MemoryMB
	p.Resources.DiskMB = recipe.DiskMB
	p.Catalog = ServiceInstallCatalog{WorkingDirectory: "/app", Install: ServiceCatalogInstall{Mode: "native-archive", PackageManager: "none"}, Startup: ServiceCatalogStartup{Mode: "native-game", Entrypoint: &entry}}
	p.Project = ServiceGitProject{Kind: "native-game", RecipeID: recipe.ID, HostPort: 32170, Subdirectory: "."}
	if err := ValidateServiceInstallPayloadV2(p); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*ServiceInstallPayloadV2){
		func(p *ServiceInstallPayloadV2) { p.Project.RecipeID = "unreviewed" }, func(p *ServiceInstallPayloadV2) { p.Project.AppID = 90 }, func(p *ServiceInstallPayloadV2) { p.Project.URL = "https://evil.invalid" }, func(p *ServiceInstallPayloadV2) { p.Project.HostPort = 65535 }, func(p *ServiceInstallPayloadV2) { p.Resources.MemoryMB = 128 }, func(p *ServiceInstallPayloadV2) { p.Catalog.Startup.Mode = "steam-game" }, func(p *ServiceInstallPayloadV2) { p.Catalog.Install.Mode = "steamcmd" }, func(p *ServiceInstallPayloadV2) { p.Project.HostIP = "127.0.0.1:1234" }, func(p *ServiceInstallPayloadV2) {
			p.Network = []ServicePortBinding{{Name: "game", Protocol: "udp", ContainerPort: 28763, HostPort: 1}}
		},
	} {
		bad := p
		mutate(&bad)
		if ValidateServiceInstallPayloadV2(bad) == nil {
			t.Fatal("unsafe archive payload accepted")
		}
	}
}
