package steamcmd

import (
	"strings"
	"testing"
)

func TestValheimEnvironment(t *testing.T) {
	good := map[string]string{"VALHEIM_NAME": "Friends", "VALHEIM_WORLD": "world_1", "VALHEIM_PASSWORD": "secret-test"}
	if ValidateEnvironment(good) != nil {
		t.Fatal("valid environment rejected")
	}
	for _, bad := range []map[string]string{
		{"VALHEIM_NAME": "Friends", "VALHEIM_WORLD": "../escape", "VALHEIM_PASSWORD": "secret-test"},
		{"VALHEIM_NAME": "Friends", "VALHEIM_WORLD": "world", "VALHEIM_PASSWORD": "tiny"},
		{"VALHEIM_NAME": "secret-test server", "VALHEIM_WORLD": "world", "VALHEIM_PASSWORD": "secret-test"},
	} {
		if ValidateEnvironment(bad) == nil {
			t.Fatal("invalid environment accepted")
		}
	}
	if !strings.Contains(StartupScript, "exec /app/project/valheim_server.x86_64") || !strings.Contains(StartupScript, "/app/project/saves") {
		t.Fatal("unmanaged process or save path")
	}
	if !strings.Contains(InstallScript, "+login anonymous +app_update 896660") {
		t.Fatal("wrong installer identity")
	}
}
