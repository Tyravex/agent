package steamgames

import (
	"strings"
	"testing"
)

func TestPlainsOfPainCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.plainsofpain.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if r.AppID != 2227360 || r.InstallBranch != "" || r.MemoryMB != 3072 || r.DiskMB != 2048 || r.StopSignal != "SIGINT" || r.StopTimeoutSeconds != 60 || r.StopCommand != "" || r.ConsoleInput || len(r.Ports) != 2 || r.LastPort() != 65534 || r.ReadyProbe != "a2s" {
		t.Fatal("unexpected contract")
	}
	for _, x := range []string{"configure_plains_of_pain", "_managed_file", "os.O_NOFOLLOW", "private_directory"} {
		if !strings.Contains(LauncherFor(r), x) {
			t.Fatal(x)
		}
	}
	if !strings.Contains(r.InstallScript(), "+@sSteamCmdForcePlatformType linux +app_update 2227360 validate") || !strings.Contains(r.InstallScript(), "7f454c4602") {
		t.Fatal("missing native verification")
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for key, vals := range map[string][]string{"SERVER_NAME": {"bad\nname", "-flags"}, "MAX_PLAYERS": {"0", "17"}, "JOIN_PASSWORD": {"short", "bad=secret12345"}, "WORLD_ID": {"0", "2147483648", "../world"}, "WORLD_SEED": {"-1", "2147483648", "nan"}, "WORLD_SIZE": {"0", "12"}, "DIFFICULTY": {"-1", "5"}, "PORT": {"32650"}, "BRANCH": {"other"}} {
		for _, value := range vals {
			if _, err := r.Environment(map[string]string{key: value}); err == nil {
				t.Fatalf("invalid %s accepted", key)
			}
		}
	}
	for _, values := range []map[string]string{{"WORLD_ID": "2147483647", "WORLD_SEED": "0", "WORLD_SIZE": "51", "DIFFICULTY": "4"}, {"WORLD_ID": "", "WORLD_SEED": "", "WORLD_SIZE": ""}} {
		if _, err := r.Environment(values); err != nil {
			t.Fatal(err)
		}
	}
}
