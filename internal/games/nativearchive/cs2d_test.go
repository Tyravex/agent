package nativearchive

import "testing"

func TestCS2DReviewedRuntimeBoundary(t *testing.T) {
	r, ok := Lookup("tyravex.cs2d.vanilla")
	if !ok || !r.Init || !r.Terminal || r.ConsoleInput || r.SupportArtifact == nil || r.Artifact.Bytes != 3903595 || r.SupportArtifact.Bytes != 29404443 || r.Binary != "cs2d_dedicated" || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" {
		t.Fatal("incorrect CS2D reviewed runtime")
	}
	if len(r.Args) != 2 || r.Args[0] != "-port" || r.Args[1] != "{game}" {
		t.Fatal("allocation must override owner cfg")
	}
	for _, v := range []map[string]string{{"SERVER_NAME": "a;sv_hostport 1"}, {"SERVER_NAME": "a\tcommand"}, {"SERVER_NAME": "a\""}, {"SERVER_NAME": "a\\"}, {"MAX_PLAYERS": "33"}, {"SERVER_PORT": "1"}} {
		if _, err := r.Environment(v); err == nil {
			t.Fatal("unsafe CS2D configuration accepted")
		}
	}
}
