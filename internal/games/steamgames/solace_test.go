package steamgames

import (
	"strings"
	"testing"
)

func TestSolacePinnedDirectIPContract(t *testing.T) {
	r, ok := Lookup("tyravex.solacecrafting.server")
	if r.FirstPort() != 1024 || r.LastPort() != 32767 {
		t.Fatal("native signed port bound lost")
	}
	if !ok || r.AppID != 1086950 || r.ConsoleInput || r.Terminal || len(r.Ports) != 1 || r.Ports[0].Protocol != "tcp" || r.StopSignal != "SIGINT" || r.ReadyPattern != "TYRAVEX_SOLACE_READY" || Capability(r) != "service.steamcmd.solace-crafting.v1" {
		t.Fatal("wrong native Solace contract")
	}
	script, err := r.InstallScriptForProfile(nil)
	if err != nil || !strings.Contains(script, "/opt/tyravex/solace/control/install.py") || strings.Contains(script, "app_update") || !strings.Contains(LauncherFor(r), "/opt/tyravex/solace/control/launch.py") {
		t.Fatal("pinned runtime delegation lost")
	}
	for _, values := range []map[string]string{{"WORLD_NAME": "../world"}, {"MAX_PLAYERS": "04"}, {"MAX_PLAYERS": "17"}, {"SERVER_NAME": " "}, {"DESCRIPTION": "a\nb"}, {"PORT": "1234"}, {"LD_PRELOAD": "/tmp/x"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unsafe owner field accepted", values)
		}
	}
	if values, err := r.Environment(map[string]string{}); err != nil || values["MAX_PLAYERS"] != "4" {
		t.Fatal("default owner values rejected")
	}
}
