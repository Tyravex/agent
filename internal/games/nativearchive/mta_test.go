package nativearchive

import "testing"

func TestMTACompiledBoundary(t *testing.T) {
	r, ok := Lookup("tyravex.multitheftauto.vanilla")
	if !ok || !r.Init || !r.Terminal || !r.ConsoleInput || r.StopCommand != "shutdown" || len(r.Ports) != 3 || r.LastPort() != 65412 || r.SupportArtifact == nil || r.ConfigurationArtifact == nil {
		t.Fatal("wrong native MTA boundary")
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for _, values := range []map[string]string{{"SERVER_NAME": " "}, {"PORT": "1"}, {"MAX_PLAYERS": "33"}, {"LAN_ONLY": "yes"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unsafe values accepted")
		}
	}
}
