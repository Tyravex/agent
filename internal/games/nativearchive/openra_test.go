package nativearchive

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOpenRABoundary(t *testing.T) {
	r, ok := Lookup("tyravex.openra.vanilla")
	if !ok {
		t.Fatal("missing recipe")
	}
	if r.DotnetMajor != 10 || r.ConsoleInput || r.Ports[0].Protocol != "tcp" || r.StopSignal != "SIGINT" {
		t.Fatal("wrong headless contract")
	}
	for _, mod := range []string{"ra", "cnc", "d2k"} {
		values, err := r.Environment(map[string]string{"GAME_MOD": mod})
		if err != nil || values["GAME_MOD"] != mod {
			t.Fatal(err)
		}
	}
	for _, bad := range []map[string]string{{"GAME_MOD": "../ra"}, {"GAME_MOD": "ts"}, {"SERVER_NAME": "a#b"}, {"SERVER_NAME": "a\nb"}, {"JOIN_PASSWORD": "short"}, {"JOIN_PASSWORD": "long-password: injected"}, {"LISTEN_PORT": "4444"}, {"ADVERTISE_ONLINE": "yes"}} {
		if _, err := r.Environment(bad); err == nil {
			t.Fatalf("accepted invalid values: %v", bad)
		}
	}
	if _, err := r.Environment(map[string]string{"JOIN_PASSWORD": "example-private-1234"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(r.Args)
	if strings.Contains(string(raw), "JOIN_PASSWORD") || !strings.Contains(string(raw), "Server.ListenPort={game}") {
		t.Fatal("secret argv or unmanaged port")
	}
	launch := LauncherFor(r)
	if !strings.Contains(launch, "configure_openra") || strings.Contains(launch, "def configure_powernukkitx") {
		t.Fatal("wrong modular launcher")
	}
}
