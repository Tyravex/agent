package nativearchive

import (
	"strings"
	"testing"
)

func TestTeeworldsAllocationAndEnvironment(t *testing.T) {
	r, ok := Lookup("tyravex.teeworlds.server")
	if !ok || !r.Init || !r.ConsoleInput || r.Terminal || r.StopCommand != "shutdown" || r.LastPort() != 65535 || Capability(r) != "service.native-archive.teeworlds.v1" {
		t.Fatal("wrong Teeworlds contract")
	}
	for _, v := range []map[string]string{{"SERVER_NAME": "a;shutdown"}, {"SERVER_NAME": ""}, {"MAX_PLAYERS": "17"}, {"MAX_PLAYERS": "08"}, {"GAME_MODE": "invalid"}, {"MAP_NAME": "../x"}, {"GAME_MODE": "ctf", "MAP_NAME": "dm1"}, {"JOIN_PASSWORD": "short"}, {"PORT": "1234"}, {"LD_PRELOAD": "/tmp/x"}} {
		if _, err := r.Environment(v); err == nil {
			t.Fatal("unsafe environment accepted", v)
		}
	}
	for _, mode := range []string{"dm", "tdm", "ctf", "lms", "lts"} {
		if _, err := r.Environment(map[string]string{"GAME_MODE": mode}); err != nil {
			t.Fatal(err)
		}
	}
	launcher := LauncherFor(r)
	if !strings.Contains(launcher, "/opt/tyravex/teeworlds/control/launch.py") || len(launcher) > 26000 {
		t.Fatal("launcher delegation drift")
	}
}
