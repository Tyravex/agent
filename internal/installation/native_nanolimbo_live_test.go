package installation

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func verifyNanoLimboApplication(t *testing.T, ctx context.Context, manager *Manager, id string, port int, restarted bool) {
	t.Helper()
	verifyNativeMinecraftStatus(t, ctx, id, port, 16, "Tyravex NanoLimbo")
	script := `import pathlib,stat,sys
p=pathlib.Path('/app/project');settings=p/'settings.yml';marker=p/'tyravex-acceptance.txt'
raw=settings.read_text();assert '  port: '+sys.argv[1]+'\n' in raw and 'logPlayersIp: false' in raw
assert stat.S_IMODE(settings.stat().st_mode)==0o600
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and 'dimension: OVERWORLD' in raw
else:marker.write_text('persistent owner data')
settings.write_text(raw.replace('  port: '+sys.argv[1]+'\n','  port: 1\n').replace('dimension: THE_END','dimension: OVERWORLD'))
print('NANOLIMBO_MANAGED_CONFIGURATION_AND_PERSISTENCE_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "NANOLIMBO_MANAGED_CONFIGURATION_AND_PERSISTENCE_OK") {
		t.Fatalf("NanoLimbo settings: %v %s", err, output)
	}
	since := time.Now().UTC().Format(time.RFC3339Nano)
	if err := manager.consoleInput(ctx, containerName(id), "version"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		output, _ := exec.CommandContext(ctx, "docker", "logs", "--since", since, containerName(id)).CombinedOutput()
		if strings.Contains(string(output), "Version: 1.14.0") {
			t.Log("NANOLIMBO_CONSOLE_AND_PERSISTENCE_OK")
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("NanoLimbo did not acknowledge the version command")
}

func verifyNanoLimboNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	output, err := exec.CommandContext(ctx, "docker", "inspect", containerName(id)).Output()
	var containers []struct {
		State struct {
			Running   bool
			ExitCode  int
			OOMKilled bool
		}
	}
	if err != nil || json.Unmarshal(output, &containers) != nil || len(containers) != 1 || containers[0].State.Running || containers[0].State.ExitCode != 0 || containers[0].State.OOMKilled {
		t.Fatalf("NanoLimbo did not exit cleanly: %v %s", err, output)
	}
	t.Log("NANOLIMBO_CLEAN_NORMAL_EXIT_OK")
}
