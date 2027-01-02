package nativearchive

import (
	"strings"
	"testing"
)

func TestSuperTuxKartAllocationAndEnvironment(t *testing.T) {
	recipe, ok := Lookup("tyravex.supertuxkart.server")
	if !ok || !recipe.Init || !recipe.ConsoleInput || recipe.Terminal || recipe.StopCommand != "quit" || recipe.LastPort() != 65534 || Capability(recipe) != "service.native-archive.supertuxkart.v1" {
		t.Fatal("wrong compiled STK contract")
	}
	if recipe.Artifact.SHA256 != "370270c7dcbecbc46b0e8fe8796ba5a64f63e4a54f1a20bca4bffd640293a596" {
		t.Fatal("source identity drift")
	}
	for _, values := range []map[string]string{{"SERVER_NAME": "a;quit"}, {"SERVER_NAME": ""}, {"MAX_PLAYERS": "21"}, {"GAME_MODE": "99"}, {"DIFFICULTY": "4"}, {"JOIN_PASSWORD": "short"}, {"PORT": "1234"}, {"LD_PRELOAD": "/tmp/x"}} {
		if _, err := recipe.Environment(values); err == nil {
			t.Fatal("unsafe environment accepted", values)
		}
	}
	for _, mode := range []string{"3", "4", "6", "7", "8"} {
		if _, err := recipe.Environment(map[string]string{"GAME_MODE": mode}); err != nil {
			t.Fatal("supported mode rejected")
		}
	}
	launcher := LauncherFor(recipe)
	if !strings.Contains(launcher, "/opt/tyravex/supertuxkart/control/launch.py") || len(launcher) > 26000 {
		t.Fatal("runtime delegation or process argument bound regressed")
	}
}
