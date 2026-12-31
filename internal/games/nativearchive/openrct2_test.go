package nativearchive

import (
	"strings"
	"testing"
)

func TestOpenRCT2Contract(t *testing.T) {
	r, ok := Lookup("tyravex.openrct2.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if !r.Init || !r.ConsoleInput || r.Terminal || r.StopCommand != "" || len(r.Ports) != 1 || r.Ports[0].Protocol != "tcp" || r.Ports[0].ContainerPort != 11753 {
		t.Fatal("incorrect headless/save-stop contract")
	}
	if _, err := r.Environment(map[string]string{"MAX_PLAYERS": "16", "JOIN_PASSWORD": "private-1234567"}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]string{{"SERVER_NAME": "bad#name"}, {"JOIN_PASSWORD": "short"}, {"MAX_PLAYERS": "17"}, {"PAUSE_EMPTY": "yes"}, {"ADVERTISE_ONLINE": "1"}, {"PARK_FILE": "../world.park"}, {"LISTEN_PORT": "4444"}} {
		if _, err := r.Environment(bad); err == nil {
			t.Fatalf("invalid value accepted: %v", bad)
		}
	}
	launch := LauncherFor(r)
	for _, required := range []string{"def configure_openrct2", "def supervise_openrct2", "NATIVE_OPENRCT2_SAVE_CONFIRMED", "os.O_NOFOLLOW", "TIOCSWINSZ", "select.select"} {
		if !strings.Contains(launch, required) {
			t.Fatal("missing boundary: " + required)
		}
	}
	if strings.Contains(strings.Join(r.Args, " "), "JOIN_PASSWORD") || strings.Contains(strings.Join(r.Args, " "), "--console") {
		t.Fatal("unsafe or obsolete argv")
	}
}
