package nativearchive

import "testing"

func TestPowerNukkitXCompiledBoundary(t *testing.T) {
	r, ok := Lookup("tyravex.powernukkitx.vanilla")
	if !ok || r.JavaMajor != 21 || r.Artifact.MainClass != "org.powernukkitx.JarStart" || !r.ConsoleInput || r.StopCommand != "stop" || r.StopTimeoutSeconds != 90 || len(r.Ports) != 2 || r.Ports[0].HostOffset != 0 || r.Ports[1].HostOffset != 0 {
		t.Fatal("wrong Bedrock/NetherNet boundary")
	}
	if _, err := r.Environment(nil); err == nil {
		t.Fatal("license accepted without an explicit decision")
	}
	if _, err := r.Environment(map[string]string{"ACCEPT_LICENSE": "true"}); err != nil {
		t.Fatal(err)
	}
	for _, values := range []map[string]string{{"ACCEPT_LICENSE": "true", "PORT": "1"}, {"ACCEPT_LICENSE": "true", "MAX_PLAYERS": "65"}, {"ACCEPT_LICENSE": "true", "SERVER_NAME": " "}, {"ACCEPT_LICENSE": "yes"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("unsafe environment accepted")
		}
	}
}
