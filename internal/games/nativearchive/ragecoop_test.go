package nativearchive

import (
	"strings"
	"testing"
)

func TestRageCoopManagedAllocationAndEnvironment(t *testing.T) {
	r, ok := Lookup("tyravex.ragecoop.server")
	if !ok || r.DotnetMajor != 10 || !r.Init || !r.ConsoleInput || r.Terminal || r.StopCommand != "shutdown" || Capability(r) != "service.native-archive.ragecoop.v1" {
		t.Fatal("wrong managed RAGECOOP contract")
	}
	for _, v := range []map[string]string{{"SERVER_NAME": "a;shutdown"}, {"SERVER_NAME": ""}, {"MAX_PLAYERS": "65"}, {"MAX_PLAYERS": "08"}, {"PORT": "1234"}, {"LD_PRELOAD": "/tmp/x"}, {"LANGUAGE": "English"}, {"SERVER_LANGUAGE": "../../x"}, {"DESCRIPTION": " trailing "}, {"WELCOME_MESSAGE": "a\tvalue"}} {
		if _, err := r.Environment(v); err == nil {
			t.Fatal("unsafe environment accepted", v)
		}
	}
	for _, language := range []string{"English", "Polski", "Deutsch"} {
		if _, err := r.Environment(map[string]string{"SERVER_LANGUAGE": language}); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(LauncherFor(r), "/opt/tyravex/ragecoop/control/launch.py") {
		t.Fatal("fixed launcher delegation missing")
	}
}
