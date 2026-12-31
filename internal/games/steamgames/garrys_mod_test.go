package steamgames

import (
	"strings"
	"testing"
)

func TestGMODCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.garrysmod.vanilla")
	if !ok || r.AppID != 4020 || r.Binary != "srcds_linux" || !r.Terminal || !r.ConsoleInput || r.StopCommand != "quit" || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" || r.DiskMB != 8192 {
		t.Fatal("wrong native Garrys Mod contract")
	}
	if !strings.Contains(r.InstallScript(), "+app_update 4020 -beta public validate") {
		t.Fatal("stable branch was not explicitly selected")
	}
	env, err := r.Environment(nil)
	if err != nil || env["STARTUP_MAP"] != "gm_construct" || env["LAN_ONLY"] != "1" {
		t.Fatal(env, err)
	}
	for _, v := range []map[string]string{{"STARTUP_MAP": "../map"}, {"STARTUP_MAP": "gm_construct;quit"}, {"MAX_PLAYERS": "33"}, {"LAN_ONLY": "false"}, {"PORT": "1"}} {
		if _, err := r.Environment(v); err == nil {
			t.Fatal("accepted unreviewed configuration", v)
		}
	}
	for _, key := range []string{"-strictportbind", "-nohltv", "{{port:game}}"} {
		if !strings.Contains(strings.Join(r.Args, " "), key) {
			t.Fatal(key)
		}
	}
}
