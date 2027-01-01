package steamgames

import (
	"strings"
	"testing"
)

func TestLongvinterCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.longvinter.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if r.AppID != 1639880 || r.MemoryMB != 4096 || r.DiskMB != 4096 || r.StopSignal != "SIGINT" || r.StopCommand != "" || r.ConsoleInput || r.Terminal || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" || r.LastPort() != 65535 || r.ReadySaveDirectory != "Longvinter/Saved/SaveGames" {
		t.Fatal("unexpected native contract")
	}
	script := LauncherFor(r)
	for _, x := range []string{"configure_longvinter", "Engine.ini.backup", "Game.ini.backup", "os.O_NOFOLLOW"} {
		if !strings.Contains(script, x) {
			t.Fatal(x)
		}
	}
	if !strings.Contains(r.InstallScript(), "app_update 1639880 -beta public validate") || !strings.Contains(r.InstallScript(), "7f454c4602") {
		t.Fatal("missing public Linux verification")
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for key, vals := range map[string][]string{"SERVER_NAME": {"bad\nname", "-flags"}, "MAX_PLAYERS": {"0", "17"}, "JOIN_PASSWORD": {"short", "not-safe-1234"}, "SERVER_MODE": {"other"}, "ADMIN_EOS_ID": {"1234", "not-an-identity"}, "PORT": {"32590"}} {
		for _, value := range vals {
			if _, err := r.Environment(map[string]string{key: value}); err == nil {
				t.Fatalf("invalid %s accepted", key)
			}
		}
	}
}
