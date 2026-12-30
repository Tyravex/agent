package nativearchive

import "testing"

func TestGTACReviewedRuntimeBoundary(t *testing.T) {
	r, ok := Lookup("tyravex.gtac.vanilla")
	if !ok || !r.Init || r.Terminal || r.ConsoleInput || r.SupportArtifact != nil || r.Binary != "Server" || r.Artifact.Format != "tar.gz" || r.Artifact.Bytes != 13446184 || len(r.Ports) != 2 || r.Ports[0].Protocol != "udp" || r.Ports[1].Protocol != "tcp" {
		t.Fatal("incorrect GTA Connected boundary")
	}
	for _, v := range []map[string]string{{"GAME_TYPE": "gta:v"}, {"MAX_PLAYERS": "128"}, {"PORT": "1234"}, {"LAN_ONLY": "yes"}} {
		if _, err := r.Environment(v); err == nil {
			t.Fatal("unsafe GTA Connected configuration accepted")
		}
	}
}
