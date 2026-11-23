package workspacefs

import (
	"os"
	"strings"
	"testing"
)

func TestMinecraftPreflightProperties(t *testing.T) {
	for _, test := range []struct {
		name, eula, properties string
		blocked                bool
	}{
		{"windows", "# accepted\r\neula=true\r\n", "# TCP\r\nserver-port = 25565\r\n", false},
		{"no newline", "eula=true", "server-port=25565", false},
		{"last port wins", "eula=true", "server-port=25565\nserver-port=25566", true},
		{"consent revoked", "eula=true\neula=false", "server-port=25565", true},
		{"bounded config", strings.Repeat("x", 65537), "server-port=25565", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			for name, data := range map[string]string{"server.jar": "test bytes", "eula.txt": test.eula, "server.properties": test.properties} {
				file, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY, 0600)
				if err != nil {
					t.Fatal(err)
				}
				file.WriteString(data)
				file.Close()
			}
			blockers := minecraftPreflight(root)["startBlockers"].([]string)
			if (len(blockers) > 0) != test.blocked {
				t.Fatalf("unexpected blockers %v", blockers)
			}
		})
	}
}
