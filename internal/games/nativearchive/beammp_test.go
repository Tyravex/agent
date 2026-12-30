package nativearchive

import "testing"

func TestBeamMPCompiledRuntimeBoundary(t *testing.T) {
	recipe, ok := Lookup("tyravex.beammp.vanilla")
	if !ok || !recipe.Init || !recipe.Terminal || !recipe.ConsoleInput || recipe.StopCommand != "exit" || recipe.Artifact.Format != "elf" || len(recipe.Ports) != 2 || recipe.Ports[0].Protocol != "tcp" || recipe.Ports[1].Protocol != "udp" {
		t.Fatal("wrong BeamMP runtime boundary")
	}
	defaults, err := recipe.Environment(nil)
	if err != nil || defaults["LAN_ONLY"] != "true" {
		t.Fatal(defaults, err)
	}
	for _, values := range []map[string]string{{"LAN_ONLY": "false"}, {"AUTH_KEY": "invalid"}, {"MAX_CARS": "21"}, {"BEAMMP_PORT": "1234"}, {"SERVER_NAME": "a\n--port=1"}} {
		if _, err := recipe.Environment(values); err == nil {
			t.Fatal("unsafe BeamMP environment accepted")
		}
	}
	if _, err := recipe.Environment(map[string]string{"LAN_ONLY": "false", "AUTH_KEY": "12345678-1234-1234-1234-123456789abc"}); err != nil {
		t.Fatal(err)
	}
}
