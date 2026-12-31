package nativearchive

import "testing"

func TestRimWorldTogetherCompiledBoundary(t *testing.T) {
	r, ok := Lookup("tyravex.rimworld.together")
	if !ok || !r.Init || !r.Terminal || !r.ConsoleInput || r.StopCommand != "quit" || r.StopTimeoutSeconds != 60 || len(r.Ports) != 1 || r.Ports[0].Protocol != "tcp" || r.Artifact.Bytes != 31693771 || r.Binary != "RTServer" || r.MemoryMB != 512 {
		t.Fatal("wrong reviewed native boundary")
	}
	values, err := r.Environment(map[string]string{"JOIN_PASSWORD": "isolated-dummy-rwt-password"})
	if err != nil || values["MAX_PLAYERS"] != "8" {
		t.Fatal(values, err)
	}
	for _, invalid := range []map[string]string{{}, {"JOIN_PASSWORD": "short"}, {"JOIN_PASSWORD": "valid-dummy-password", "MAX_PLAYERS": "33"}, {"JOIN_PASSWORD": "valid-dummy-password", "SERVER_NAME": " "}, {"JOIN_PASSWORD": "valid-dummy-password", "PORT": "1"}} {
		if _, err := r.Environment(invalid); err == nil {
			t.Fatal("unsafe environment accepted")
		}
	}
}
