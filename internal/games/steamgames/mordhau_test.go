package steamgames

import (
	"strings"
	"testing"
)

func TestMordhauCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.mordhau.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if r.AppID != 629800 || r.MemoryMB != 4096 || r.DiskMB != 8192 || r.StopSignal != "SIGINT" || r.StopCommand != "" || r.ConsoleInput || r.Terminal || len(r.Ports) != 3 || r.LastPort() != 65533 {
		t.Fatal("unexpected native contract")
	}
	for _, x := range []string{"configure_mordhau", "_managed_unreal_ini", "os.O_NOFOLLOW", "secrets.token_urlsafe"} {
		if !strings.Contains(LauncherFor(r), x) {
			t.Fatal(x)
		}
	}
	if !strings.Contains(r.InstallScript(), "app_update 629800 validate") || !strings.Contains(r.InstallScript(), "7f454c4602") || strings.Contains(r.InstallScript(), "-beta public") {
		t.Fatal("unexpected install syntax")
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for key, vals := range map[string][]string{"SERVER_NAME": {"bad\nname", "-flags"}, "MAX_PLAYERS": {"0", "17"}, "MAX_TICK_RATE": {"19", "61"}, "JOIN_PASSWORD": {"short", "not=safe123456"}, "ADMIN_PASSWORD": {"default", "bad\npassword1234"}, "STARTUP_MAP": {"../map", "FFA_ThePit?exec=quit"}, "PORT": {"32610"}} {
		for _, value := range vals {
			if _, err := r.Environment(map[string]string{key: value}); err == nil {
				t.Fatalf("invalid %s accepted", key)
			}
		}
	}
}
