package steamgames

import (
	"strings"
	"testing"
)

func TestNMRIHCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.nmrih.vanilla")
	if !ok || r.AppID != 317670 || r.Binary != "srcds_linux" || !r.Terminal || !r.ConsoleInput || r.StopCommand != "quit" || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" || r.DiskMB != 8192 {
		t.Fatal("wrong native NMRiH contract")
	}
	env, err := r.Environment(nil)
	if err != nil || env["STARTUP_MAP"] != "nmo_broadway" || env["LAN_ONLY"] != "1" {
		t.Fatal(env, err)
	}
	for _, v := range []map[string]string{{"STARTUP_MAP": "../map"}, {"STARTUP_MAP": "nmo_broadway;quit"}, {"MAX_PLAYERS": "9"}, {"LAN_ONLY": "false"}, {"PORT": "1"}} {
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
