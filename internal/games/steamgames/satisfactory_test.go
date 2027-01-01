package steamgames

import (
	"strings"
	"testing"
)

func TestSatisfactoryCompiledNativeOwnershipAndPorts(t *testing.T) {
	r, ok := Lookup("tyravex.satisfactory.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if r.AppID != 1690800 || r.Binary != "Engine/Binaries/Linux/FactoryServer-Linux-Shipping" || r.ConsoleInput || r.Terminal || r.StopCommand != "" || r.StopSignal != "SIGTERM" || r.StopTimeoutSeconds != 180 || r.MemoryMB != 8192 || len(r.Ports) != 3 || r.LastPort() != 65534 || r.Ports[1].HostOffset != 0 || r.Ports[1].Protocol != "tcp" || r.Ports[2].HostOffset != 1 {
		t.Fatal("unexpected native contract")
	}
	if !strings.Contains(r.InstallScript(), "+@sSteamCmdForcePlatformType linux +app_update 1690800 -beta public validate") || !strings.Contains(r.InstallScript(), "7f454c4602") {
		t.Fatal("native installation verification missing")
	}
	launcher := LauncherFor(r)
	for _, required := range []string{"launch_satisfactory", "ssl.CERT_REQUIRED", "private_bindings", "SetClientPassword", "SaveGame", "Shutdown"} {
		if !strings.Contains(launcher, required) {
			t.Fatalf("missing %s", required)
		}
	}
	valid := map[string]string{"ADMIN_PASSWORD": "IsolatedAdmin12345"}
	if _, err := r.Environment(valid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Environment(nil); err == nil {
		t.Fatal("missing administrator secret accepted")
	}
	for key, values := range map[string][]string{"SERVER_NAME": {"Name ", "-flag", "name\nline"}, "MAX_PLAYERS": {"0", "5"}, "STARTING_LOCATION": {"unknown"}, "WORLD_NAME": {"../world", "Bad World"}, "JOIN_PASSWORD": {"short", "bad=secret12345"}, "ADMIN_PASSWORD": {"short", "secret with spaces"}, "TYRAVEX_GAME_HOST_PORT": {"1"}} {
		for _, value := range values {
			copy := map[string]string{"ADMIN_PASSWORD": "IsolatedAdmin12345", key: value}
			if _, err := r.Environment(copy); err == nil {
				t.Fatalf("invalid %s accepted", key)
			}
		}
	}
	for _, arg := range r.Args {
		if strings.Contains(arg, "PASSWORD") {
			t.Fatal("secret in native argv")
		}
	}
}
