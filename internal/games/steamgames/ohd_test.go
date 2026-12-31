package steamgames

import (
	"strings"
	"testing"
)

func TestOHDCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.operationharshdoorstop.vanilla")
	if !ok || r.AppID != 950900 || r.ConsoleInput || r.StopCommand != "" || r.StopSignal != "SIGTERM" || r.MemoryMB != 2048 {
		t.Fatal("wrong native OHD contract")
	}
	if len(r.Ports) != 2 || r.Ports[0].Protocol != "udp" || r.Ports[1].Protocol != "udp" || r.Ports[1].HostOffset != 1 || r.LastPort() != 65534 {
		t.Fatal("adjacent UDP allocations required")
	}
	if !strings.Contains(r.InstallScript(), "+app_update 950900 -beta public validate") || !strings.Contains(r.InstallScript(), "7f454c46") {
		t.Fatal("wrong platform/branch")
	}
	for _, name := range []string{" ", "x\" -EnableRCON", "name\\tail", "line\nnext", "x\x1bcode", "x\u2028next", "long" + strings.Repeat("x", 61)} {
		if _, err := r.Environment(map[string]string{"SERVER_NAME": name}); err == nil {
			t.Fatal("engine argument injection accepted")
		}
	}
	if _, err := r.Environment(map[string]string{"SERVER_NAME": "Tyravex OHD (test)"}); err != nil {
		t.Fatal(err)
	}
	for _, input := range []map[string]string{{"MAX_PLAYERS": "9"}, {"PORT": "1"}, {"RCON_PASSWORD": "unsupported"}} {
		if _, err := r.Environment(input); err == nil {
			t.Fatal("unreviewed input accepted")
		}
	}
	if !strings.Contains(LauncherFor(r), "configure_ohd") {
		t.Fatal("validated stock Steam profile missing")
	}
}
