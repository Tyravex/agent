package steamgames

import (
	"strings"
	"testing"
)

func TestLeft4DeadCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.left4dead.vanilla")
	if !ok || r.AppID != 222840 || r.Binary != "srcds_linux" || !r.Terminal || !r.ConsoleInput || r.StopCommand != "quit" || r.DiskMB != 16384 {
		t.Fatal("wrong native Left 4 Dead contract")
	}
	script := r.InstallScript()
	if !strings.Contains(script, "+@sSteamCmdForcePlatformType linux +app_update 222840 validate") || strings.Contains(script, "PlatformType windows") || !strings.Contains(script, "7f454c46") {
		t.Fatal("native-only official download and ELF check required")
	}
	env, err := r.Environment(nil)
	if err != nil || env["STARTUP_MAP"] != "l4d_hospital01_apartment" || env["LAN_ONLY"] != "1" {
		t.Fatal(env, err)
	}
	for _, values := range []map[string]string{{"GAME_MODE": "versus"}, {"STARTUP_MAP": "../map"}, {"PORT": "1"}, {"MAX_PLAYERS": "99"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unreviewed configuration", values)
		}
	}
	if strings.Contains(strings.Join(r.Args, " "), "-insecure") {
		t.Fatal("VAC should not be disabled")
	}
}
