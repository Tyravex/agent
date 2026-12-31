package steamgames

import (
	"strings"
	"testing"
)

func TestLeft4Dead2CompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.left4dead2.vanilla")
	if !ok || r.AppID != 222860 || r.Binary != "srcds_linux" || !r.Terminal || !r.ConsoleInput || r.StopCommand != "quit" || r.DiskMB != 16384 {
		t.Fatal("wrong native Left 4 Dead 2 contract")
	}
	if !strings.Contains(strings.Join(r.Args, " "), "+mp_gamemode {{env:GAME_MODE}} +map") {
		t.Fatal("mode must be selected before the startup map")
	}
	script := r.InstallScript()
	if !strings.Contains(script, "+@sSteamCmdForcePlatformType windows +app_update 222860 validate +@sSteamCmdForcePlatformType linux +app_update 222860 validate") {
		t.Fatal("reviewed official platform sequence missing")
	}
	env, err := r.Environment(nil)
	if err != nil || env["GAME_MODE"] != "coop" || env["STARTUP_MAP"] != "c1m1_hotel" || env["LAN_ONLY"] != "1" {
		t.Fatal(env, err)
	}
	for _, values := range []map[string]string{{"GAME_MODE": "versus;quit"}, {"GAME_MODE": "scavenge"}, {"STARTUP_MAP": "../map"}, {"PORT": "1"}, {"MAX_PLAYERS": "99"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unreviewed configuration", values)
		}
	}
	if strings.Contains(strings.Join(r.Args, " "), "-insecure") {
		t.Fatal("VAC should not be disabled")
	}
}
