package steamgames

import (
	"strings"
	"testing"
)

func TestPuckCompiledContract(t *testing.T) {
	r, ok := Lookup("tyravex.puck.vanilla")
	if !ok || r.AppID != 3481440 || r.Binary != "Puck" || r.ConsoleInput || r.StopCommand != "" || r.StopSignal != "SIGINT" || r.MemoryMB != 512 {
		t.Fatal("wrong native stock Puck contract")
	}
	if len(r.Ports) != 2 || r.Ports[0].Protocol != "udp" || r.Ports[1].Protocol != "tcp" || r.Ports[1].HostOffset != 0 || r.LastPort() != 65535 {
		t.Fatal("one shared TCP/UDP port required")
	}
	if !strings.Contains(r.InstallScript(), "+app_update 3481440 -beta public validate") || !strings.Contains(r.InstallScript(), "7f454c46") {
		t.Fatal("wrong native branch")
	}
	for _, input := range []map[string]string{{"SERVER_NAME": " "}, {"SERVER_NAME": "line\x1bcode"}, {"SERVER_NAME": "line\u2028next"}, {"MAX_PLAYERS": "13"}, {"PORT": "1"}, {"SERVER_PASSWORD": "unsupported"}, {"PUBLIC": "yes"}} {
		if _, err := r.Environment(input); err == nil {
			t.Fatal("invalid configuration accepted", input)
		}
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(LauncherFor(r), "configure_puck") || !strings.Contains(strings.Join(r.Args, " "), "--musicPath /app/.puck-no-music") {
		t.Fatal("managed settings or empty library missing")
	}
}
