package nativearchive

import (
	"strings"
	"testing"
)

func TestTachyonManagedAllocationAndEnvironment(t *testing.T) {
	r, ok := Lookup("tyravex.tachyon.server")
	if !ok || r.JavaMajor != 21 || !r.Init || !r.ConsoleInput || r.Terminal || r.StopCommand != "/exit" || Capability(r) != "service.native-archive.tachyon.v1" || len(r.Ports) != 2 {
		t.Fatal("wrong managed Tachyon contract")
	}
	for _, v := range []map[string]string{{"AUTOSAVE_SECONDS": "29"}, {"AUTOSAVE_SECONDS": "0300"}, {"AUTOSAVE_SECONDS": "3601"}, {"LEVEL_TIMEOUT_SECONDS": "9"}, {"PORT": "1234"}, {"LD_PRELOAD": "/tmp/x"}} {
		if _, err := r.Environment(v); err == nil {
			t.Fatal("unsafe environment accepted", v)
		}
	}
	if !strings.Contains(LauncherFor(r), "/opt/tyravex/tachyon/control/launch.py") {
		t.Fatal("fixed launcher delegation missing")
	}
}
