package nativearchive

import (
	"strings"
	"testing"
)

func TestMCGalaxyContract(t *testing.T) {
	r, ok := Lookup("tyravex.classicube.mcgalaxy")
	if !ok {
		t.Fatal("missing recipe")
	}
	if !r.Init || !r.ConsoleInput || r.Terminal || r.StopCommand != "/shutdown 1" || r.DotnetMajor != 10 || len(r.Ports) != 1 || r.Ports[0].Protocol != "tcp" || r.Ports[0].ContainerPort != 25565 {
		t.Fatal("incorrect standalone lifecycle contract")
	}
	if _, err := r.Environment(map[string]string{"MAX_PLAYERS": "32", "USE_WHITELIST": "true", "WORLD_NAME": "My_world-2"}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]string{{"SERVER_NAME": "bad#name"}, {"WORLD_NAME": "../world"}, {"MAX_PLAYERS": "33"}, {"USE_WHITELIST": "yes"}, {"ADVERTISE_ONLINE": "1"}, {"LISTEN_PORT": "4444"}, {"UseMySQL": "true"}} {
		if _, err := r.Environment(bad); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
	launch := LauncherFor(r)
	for _, required := range []string{"def configure_mcgalaxy", "def validate_mcgalaxy_level", "verify-lan-ips", "https://www.classicube.net/heartbeat.jsp", "os.O_NOFOLLOW"} {
		if !strings.Contains(launch, required) {
			t.Fatal("missing boundary: " + required)
		}
	}
	if len(r.Args) != 0 || r.Artifact.Bytes != 4229672 || r.Artifact.Format != "tar.gz" {
		t.Fatal("unpinned source contract")
	}
}
