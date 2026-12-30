package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func verifyLimboApplication(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	verifyNativeMinecraftStatus(t, ctx, id, port, 16, "Tyravex Limbo")
	script := `import pathlib,sys
p=pathlib.Path('/app/project');marker=p/'tyravex-acceptance.txt';settings=p/'server.properties'
raw=settings.read_text();assert 'server-port='+sys.argv[1] in raw and 'log-player-ip-addresses=false' in raw
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and 'allow-chat=false' in raw
else:
 marker.write_text('persistent owner data');settings.write_text(raw+'\nallow-chat=false\nserver-port=1\n')
print('LIMBO_CONFIGURATION_AND_PERSISTENCE_OK')
`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "LIMBO_CONFIGURATION_AND_PERSISTENCE_OK") {
		t.Fatal(err, string(out))
	}
	t.Log("LIMBO_CONFIGURATION_AND_PERSISTENCE_OK")
}
