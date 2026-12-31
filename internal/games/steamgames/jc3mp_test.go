package steamgames

import (
	"strings"
	"testing"
)

func TestJC3MPContract(t *testing.T) {
	r, ok := Lookup("tyravex.justcause3.multiplayer")
	if !ok {
		t.Fatal("missing recipe")
	}
	if !r.ConsoleInput || r.Terminal || r.StopCommand != "quit" || r.AppID != 619960 || r.LastPort() != 65532 || len(r.Ports) != 3 {
		t.Fatal("wrong native server contract")
	}
	if !strings.Contains(r.InstallScript(), "+app_update 619960 -beta public validate") || !strings.Contains(r.InstallScript(), "7f454c4602") {
		t.Fatal("public Linux ELF64 contract missing")
	}
	for _, bad := range []map[string]string{{"SERVER_NAME": " "}, {"SERVER_NAME": "line\nnext"}, {"JOIN_PASSWORD": "short"}, {"JOIN_PASSWORD": "private\ninjection"}, {"MAX_PLAYERS": "33"}, {"MAX_TICK_RATE": "61"}, {"ADVERTISE_ONLINE": "1"}, {"PORT": "4444"}} {
		if _, err := r.Environment(bad); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
	if _, err := r.Environment(map[string]string{"JOIN_PASSWORD": "private-test-1234"}); err != nil {
		t.Fatal(err)
	}
	launch := LauncherFor(r)
	for _, required := range []string{"def configure_jc3mp", "def supervise_application", "stop_aliases=(b'exit',)", "signal_command=b'quit'", "CancellableApplicationInput", "os.O_NOFOLLOW"} {
		if !strings.Contains(launch, required) {
			t.Fatal("missing boundary: " + required)
		}
	}
	if len(r.Args) != 0 {
		t.Fatal("configuration and secrets must remain outside argv")
	}
}
