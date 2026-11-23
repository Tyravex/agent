package protocol

import (
	"strings"
	"testing"
)

func TestMinecraftProjectValidation(t *testing.T) {
	command, err := DecodeServiceInstallCommandV2([]byte(validInstallV2JSON()))
	if err != nil {
		t.Fatal(err)
	}
	p := command.Parameters
	version, entry := "21", "server.jar"
	p.Catalog.Install = ServiceCatalogInstall{Mode: "minecraft", PackageManager: "none"}
	p.Catalog.Startup = ServiceCatalogStartup{Mode: "java-jar", Entrypoint: &entry}
	p.Catalog.RuntimeVersion = &version
	p.Project = ServiceGitProject{Kind: "minecraft", Subdirectory: ".", Version: "1.21.4", URL: "https://piston-data.mojang.com/v1/objects/" + strings.Repeat("a", 40) + "/server.jar", SHA1: strings.Repeat("a", 40), Bytes: 1024, JavaMajor: 21, HostPort: 25565, EULAAccepted: true}
	if err = ValidateServiceInstallPayloadV2(p); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*ServiceInstallPayloadV2){func(p *ServiceInstallPayloadV2) { p.Project.EULAAccepted = false }, func(p *ServiceInstallPayloadV2) { p.Project.HostPort = 80 }, func(p *ServiceInstallPayloadV2) { p.Project.URL = "https://localhost/server.jar" }, func(p *ServiceInstallPayloadV2) { p.Project.JavaMajor = 25 }, func(p *ServiceInstallPayloadV2) { p.Project.Kind = "files" }} {
		invalid := p
		mutate(&invalid)
		if ValidateServiceInstallPayloadV2(invalid) == nil {
			t.Fatal("invalid Minecraft project accepted")
		}
	}
}
