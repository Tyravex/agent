package installation

import (
	"context"
	dockerRuntime "github.com/Tyravex/agent/internal/runtime/docker"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Test only this acceptance service: verify the private effective settings and an inert owner file.
func verifyBeamMPConfiguration(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	script := `from pathlib import Path
import sys,tomllib,stat
root=Path('/app/project');private=Path('/app/.native-beammp/ServerConfig.toml')
owner=tomllib.loads((root/'ServerConfig.toml').read_text());effective=tomllib.loads(private.read_text())
assert effective['General']['Port']==int(sys.argv[1]) and effective['General']['Private'] is True
assert effective['General']['MaxPlayers']==8 and effective['General']['MaxCars']==2
assert effective['General']['Name']=='Tyravex BeamMP'
assert not owner['General'].get('AuthKey')
assert stat.S_IMODE(private.stat().st_mode)==0o600
marker=root/'Resources/Server/tyravex-acceptance/marker.txt'
if sys.argv[2]=='true':assert marker.read_text()=='persistent-owner-data'
else:
 marker.parent.mkdir(parents=True,exist_ok=True);marker.write_text('persistent-owner-data')
print('BEAMMP_CONFIGURATION_OK')`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "BEAMMP_CONFIGURATION_OK") {
		t.Fatalf("BeamMP effective configuration failed: %v %s", err, output)
	}
	flag, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.Config.Tty}}", containerName(id)).CombinedOutput()
	if err != nil || strings.TrimSpace(string(flag)) != "true" {
		t.Fatalf("BeamMP console requires the reviewed persistent TTY: %v %s", err, flag)
	}
	if !restarted {
		since := time.Now().UTC().Format(time.RFC3339Nano)
		if err := dockerRuntime.NewRuntime().RunServiceInput(ctx, containerName(id), "version"); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(8 * time.Second)
		found := false
		for time.Now().Before(deadline) {
			log, _ := exec.CommandContext(ctx, "docker", "logs", "--since", since, containerName(id)).CombinedOutput()
			if strings.Contains(string(log), "OpenSSL") {
				found = true
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if !found {
			t.Fatal("BeamMP console command produced no application version response")
		}
		t.Log("BEAMMP_APPLICATION_CONSOLE_OK")
	}
	t.Log("BEAMMP_CONFIGURATION_OK")
}
