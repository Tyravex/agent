package workspacefs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateMinecraftConsoleReadValidatesSettingsWithoutReturningSecrets(t *testing.T) {
	for _, tt := range []struct {
		name, enabled, port, password string
		ready                         bool
	}{
		{"disabled", "false", "25575", strings.Repeat("a", 64), false},
		{"short-password", "true", "25575", "short", false},
		{"overlong-password", "true", "25575", strings.Repeat("a", 257), false},
		{"wrong-port", "true", "25576", strings.Repeat("a", 64), false},
		{"ready", "true", "25575", strings.Repeat("a", 64), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, backups := minecraftFixture(t)
			data := "motd=Actual server\nenable-rcon=" + tt.enabled + "\nrcon.port=" + tt.port + "\nrcon.password=" + tt.password + "\n"
			if err := os.WriteFile(filepath.Join(root, "project", "server.properties"), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			view := minecraftCall(t, root, backups, "console.read", nil)
			if len(view) != 1 || view["controlsEnabled"] != tt.ready {
				t.Fatalf("unexpected control readiness: %#v", view)
			}
			encoded, _ := json.Marshal(view)
			if strings.Contains(string(encoded), tt.password) || strings.Contains(string(encoded), "password") || strings.Contains(string(encoded), "motd") {
				t.Fatal("private configuration escaped")
			}
			after, err := os.ReadFile(filepath.Join(root, "project", "server.properties"))
			if err != nil || string(after) != data {
				t.Fatal("availability check changed the configuration")
			}
		})
	}
}
