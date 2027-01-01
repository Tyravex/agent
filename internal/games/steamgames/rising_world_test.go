package steamgames

import (
	"strings"
	"testing"
)

func TestRisingWorldCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.risingworld.unity.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if r.AppID != 339010 || r.InstallBranch != "" || r.MemoryMB != 4096 || r.DiskMB != 4096 || r.StopSignal != "SIGTERM" || r.StopCommand != "" || r.ConsoleInput || r.Terminal || len(r.Ports) != 3 || r.FirstPort() != 1025 || r.LastPort() != 65535 || r.ReadyProbe != "rising-world-http" {
		t.Fatal("unexpected contract")
	}
	if r.Ports[2].HostOffset != -1 || r.Ports[2].Protocol != "tcp" {
		t.Fatal("HTTP query must be game minus one")
	}
	for _, x := range []string{"configure_rising_world", "_managed_file", "os.O_NOFOLLOW", "World_CreateBackupBeforeConversion"} {
		if !strings.Contains(LauncherFor(r), x) {
			t.Fatal(x)
		}
	}
	if !strings.Contains(r.InstallScript(), "+@sSteamCmdForcePlatformType linux +app_update 339010 validate") || !strings.Contains(r.InstallScript(), "7f454c4602") {
		t.Fatal("missing native verification")
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for key, vals := range map[string][]string{"SERVER_NAME": {"bad\nname", "-flags"}, "MAX_PLAYERS": {"0", "17"}, "JOIN_PASSWORD": {"short", "bad=secret12345"}, "WORLD_NAME": {"../world", "world/path", ".", "World ", " World"}, "WORLD_SEED": {"-1", "2147483648", "nan"}, "SERVER_MODE": {"other"}, "PORT": {"32670"}, "BRANCH": {"legacy"}} {
		for _, value := range vals {
			if _, err := r.Environment(map[string]string{key: value}); err == nil {
				t.Fatalf("invalid %s accepted", key)
			}
		}
	}
	for _, values := range []map[string]string{{"WORLD_NAME": "My World", "WORLD_SEED": "0", "SERVER_MODE": "pvp"}, {"WORLD_NAME": "", "WORLD_SEED": ""}} {
		if _, err := r.Environment(values); err != nil {
			t.Fatal(err)
		}
	}
}
