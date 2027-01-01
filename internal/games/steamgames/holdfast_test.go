package steamgames

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHoldfastCompiledNativeProfiles(t *testing.T) {
	r, ok := Lookup("tyravex.holdfast.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if r.AppID != 1424230 || r.Binary != "Holdfast NaW" || r.ConsoleInput || r.Terminal || r.StopCommand != "" || r.StopSignal != "SIGINT" || r.StopTimeoutSeconds != 60 || r.MemoryMB != 4096 || r.DiskMB != 16384 || len(r.Ports) != 2 || r.LastPort() != 65534 || r.Ports[1].HostOffset != 1 {
		t.Fatal("unexpected native contract")
	}
	if !strings.Contains(r.InstallScript(), "+@sSteamCmdForcePlatformType linux +app_update 1424230 validate") || !strings.Contains(r.InstallScript(), "test -s '/app/project/Holdfast NaW'") || !strings.Contains(r.InstallScript(), "7f454c4602") {
		t.Fatal("native installation verification missing")
	}
	if !strings.Contains(LauncherFor(r), "configure_holdfast") || !strings.Contains(LauncherFor(r), "selectedProfile") {
		t.Fatal("profile-aware bounded launcher missing")
	}
	for _, id := range []string{"nations", "frontlines"} {
		raw, err := r.LaunchConfiguration(&id)
		if err != nil {
			t.Fatal(err)
		}
		var d map[string]any
		if json.Unmarshal(raw, &d) != nil || d["selectedProfile"] != id {
			t.Fatal("profile not delivered")
		}
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for key, values := range map[string][]string{"SERVER_NAME": {"Name ", "-flag", "name\nline"}, "MAX_PLAYERS": {"0", "17"}, "SERVER_REGION": {"unknown"}, "JOIN_PASSWORD": {"short", "bad=secret12345"}, "ADMIN_PASSWORD": {"short", "secret with spaces"}, "PROFILE_ID": {"frontlines"}, "TYRAVEX_GAME_HOST_PORT": {"1"}} {
		for _, value := range values {
			if _, err := r.Environment(map[string]string{key: value}); err == nil {
				t.Fatalf("invalid %s accepted", key)
			}
		}
	}
}
