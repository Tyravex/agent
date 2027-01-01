package nativearchive

import (
	"strings"
	"testing"
)

func TestLACOnlineNativeContract(t *testing.T) {
	r, ok := Lookup("tyravex.lac.online")
	if !ok {
		t.Fatal("missing LAC recipe")
	}
	if r.MemoryMB != 1024 || r.DiskMB != 1024 || r.ConsoleInput || r.Terminal || r.StopCommand != "" || r.StopSignal != "SIGINT" || r.StopTimeoutSeconds != 60 || len(r.Ports) != 1 || r.Ports[0].Protocol != "udp" || r.Ports[0].ContainerPort != 7777 || r.Artifact.Bytes != 153601536 || r.JavaMajor != 0 || r.DotnetMajor != 0 {
		t.Fatal("wrong native server contract")
	}
	if !strings.Contains(LauncherFor(r), "XDG_CONFIG_HOME") || !strings.Contains(LauncherFor(r), "seen_sections") || !strings.Contains(LauncherFor(r), "private_value") || !strings.Contains(LauncherFor(r), "os.O_NOFOLLOW") {
		t.Fatal("missing configuration boundary")
	}
	if _, err := r.Environment(nil); err != nil {
		t.Fatal(err)
	}
	for _, values := range []map[string]string{{"ADMIN_CODE": "123"}, {"ADMIN_CODE": "123456789012\n2"}, {"RP_PASSWORD": "short"}, {"RP_USERNAME": "HOST/other"}, {"JOIN_PASSWORD": "none"}, {"STARTUP_MAP": "../City"}, {"MAX_PLAYERS": "17"}, {"ADVERTISE_ONLINE": "yes"}, {"PORT": "32580"}} {
		if _, err := r.Environment(values); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
}
