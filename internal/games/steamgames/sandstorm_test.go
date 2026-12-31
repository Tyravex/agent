package steamgames

import (
	"strings"
	"testing"
)

func TestSandstormCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.insurgency.sandstorm")
	if !ok || r.AppID != 581330 || r.Binary != "Insurgency/Binaries/Linux/InsurgencyServer-Linux-Shipping" || r.ConsoleInput || r.StopCommand != "" || r.StopSignal != "SIGTERM" || r.MemoryMB != 2048 {
		t.Fatal("wrong native Sandstorm contract")
	}
	if len(r.Ports) != 2 || r.Ports[0].Protocol != "udp" || r.Ports[1].Protocol != "udp" || r.Ports[1].HostOffset != 1 || r.LastPort() != 65534 {
		t.Fatal("adjacent UDP allocations required")
	}
	if !strings.Contains(r.InstallScript(), "+app_update 581330 -beta public validate") || !strings.Contains(r.InstallScript(), "7f454c46") {
		t.Fatal("wrong platform/branch")
	}
	for _, input := range []map[string]string{{"SERVER_NAME": " "}, {"SERVER_NAME": "line\x1bcode"}, {"SERVER_NAME": "line\u2028next"}, {"MAX_PLAYERS": "9"}, {"PORT": "1"}, {"GSLT": "unsupported"}} {
		if _, err := r.Environment(input); err == nil {
			t.Fatal("invalid configuration accepted", input)
		}
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(LauncherFor(r), "configure_sandstorm") || !strings.Contains(strings.Join(r.Args, " "), "-LogCmds=LogPros off") {
		t.Fatal("managed settings or SDK privacy missing")
	}
}
