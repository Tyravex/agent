package protocol

import (
	"github.com/Tyravex/agent/internal/steamcmd"
	"testing"
)

func TestValheimProjectContract(t *testing.T) {
	command, err := DecodeServiceInstallCommandV2([]byte(validInstallV2JSON()))
	if err != nil {
		t.Fatal(err)
	}
	p := command.Parameters
	p.Egg.Key = "tyravex.valheim.vanilla"
	p.Runtime.Image = steamcmd.BaseImage
	p.Resources.MemoryMB = 4096
	p.Resources.DiskMB = 10240
	p.Catalog = ServiceInstallCatalog{WorkingDirectory: "/app", Install: ServiceCatalogInstall{Mode: "steamcmd", PackageManager: "none"}, Startup: ServiceCatalogStartup{Mode: "valheim"}}
	p.Project = ServiceGitProject{Kind: "steam", AppID: 896660, HostPort: 2456, Subdirectory: "."}
	if err := ValidateServiceInstallPayloadV2(p); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*ServiceInstallPayloadV2){
		func(v *ServiceInstallPayloadV2) { v.Project.AppID = 123 }, func(v *ServiceInstallPayloadV2) { v.Project.HostPort = 65535 },
		func(v *ServiceInstallPayloadV2) { v.Runtime.Image = "untrusted:latest" }, func(v *ServiceInstallPayloadV2) { v.Project.RepositoryURL = "https://example.com" },
		func(v *ServiceInstallPayloadV2) { v.Resources.MemoryMB = 512 }, func(v *ServiceInstallPayloadV2) { v.Catalog.Install.Mode = "nodejs" },
	} {
		bad := p
		mutate(&bad)
		if ValidateServiceInstallPayloadV2(bad) == nil {
			t.Fatal("unsafe Steam project accepted")
		}
	}
}

func TestDSTPrimaryPortRange(t *testing.T) {
	command, err := DecodeServiceInstallCommandV2([]byte(validInstallV2JSON()))
	if err != nil {
		t.Fatal(err)
	}
	p := command.Parameters
	entry := "bin64/dontstarve_dedicated_server_nullrenderer_x64"
	p.Egg.Key = "tyravex.dontstarvetogether.vanilla"
	p.Runtime.Image = steamcmd.BaseImage
	p.Resources.MemoryMB = 2048
	p.Resources.DiskMB = 8192
	p.Variables = []ServiceInstallVariable{}
	p.Catalog = ServiceInstallCatalog{WorkingDirectory: "/app", Install: ServiceCatalogInstall{Mode: "steamcmd", PackageManager: "none"}, Startup: ServiceCatalogStartup{Mode: "steam-game", Entrypoint: &entry}}
	p.Project = ServiceGitProject{Kind: "steam", AppID: 343050, HostPort: 10999, Subdirectory: "."}
	for _, port := range []int{10998, 10999, 11018} {
		p.Project.HostPort = port
		if err := ValidateServiceInstallPayloadV2(p); err != nil {
			t.Fatal(port, err)
		}
	}
	for _, port := range []int{10997, 11019, 32170, 65535} {
		p.Project.HostPort = port
		if ValidateServiceInstallPayloadV2(p) == nil {
			t.Fatal("incompatible DST primary port accepted", port)
		}
	}
}
