package nativearchive

import "testing"

func TestCloneHeroCompiledBoundary(t *testing.T) {
	r, ok := Lookup("tyravex.clonehero.vanilla")
	if !ok || !r.Init || !r.Terminal || r.ConsoleInput || r.StopCommand != "" || r.StopTimeoutSeconds != 30 || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" || r.Artifact.Bytes != 71728916 || r.Binary != "build/linux-x64/Server" || r.MemoryMB != 512 {
		t.Fatal("wrong server-only boundary")
	}
	values, err := r.Environment(nil)
	if err != nil || values["MAX_PLAYERS"] != "4" {
		t.Fatal(values, err)
	}
	for _, invalid := range []map[string]string{{"SERVER_NAME": " "}, {"MAX_PLAYERS": "5"}, {"MAX_SPECTATORS": "5"}, {"PORT": "1"}, {"SERVER_PASSWORD": "not-a-supported-variable"}} {
		if _, err := r.Environment(invalid); err == nil {
			t.Fatal("unsafe environment accepted")
		}
	}
}
