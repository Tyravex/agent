package steamgames

import (
	"strings"
	"testing"
)

func TestNuclearOptionCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.nuclearoption.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if r.AppID != 3930080 || r.Binary != "NuclearOptionServer.x86_64" || r.MemoryMB != 2048 || r.DiskMB != 4096 || r.ConsoleInput || r.Terminal || r.StopCommand != "" || r.StopSignal != "SIGINT" || r.StopTimeoutSeconds != 60 || r.LastPort() != 65534 || r.ReadyProbe != "" {
		t.Fatal("unexpected native contract")
	}
	script := LauncherFor(r)
	for _, value := range []string{"configure_nuclear_option", "DedicatedServerConfig.json", "IsOverride", "XDG_CONFIG_HOME", "os.O_NOFOLLOW"} {
		if !strings.Contains(script, value) {
			t.Fatalf("missing %s", value)
		}
	}
	for _, arg := range r.Args {
		if strings.Contains(arg, "ServerRemoteCommands") || strings.Contains(arg, "JOIN_PASSWORD") {
			t.Fatal("unsafe native command line")
		}
	}
	if !strings.Contains(r.InstallScript(), "app_update 3930080 -beta public validate") || !strings.Contains(r.InstallScript(), "7f454c4602") {
		t.Fatal("missing pinned public Linux install")
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for key, values := range map[string][]string{"SERVER_NAME": {" ", "bad\nname", "bad\u2028name"}, "JOIN_PASSWORD": {"short", "not safe password"}, "MAX_PLAYERS": {"0", "17"}, "FPS_LIMIT": {"9", "61"}, "ADVERTISE_ONLINE": {"yes"}, "PORT": {"32580"}} {
		for _, value := range values {
			if _, err := r.Environment(map[string]string{key: value}); err == nil {
				t.Fatalf("accepted unsafe %s", key)
			}
		}
	}
}
