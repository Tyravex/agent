package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// Socket/configuration acceptance makes no claim of authenticated player joins.
func verifyPuckApplication(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	script := `import json,pathlib,stat,sys
root=pathlib.Path('/app/project');path=root/'server_config.json';data=json.loads(path.read_bytes());port=int(sys.argv[1])
assert data['port']==port and data['maxPlayers']==12 and data['isPublic']==False
assert data['password'] is None and data['mods']==[] and data['useVoip']==False
assert stat.S_IMODE(path.stat().st_mode)==0o600
for protocol in ['udp','tcp']:
 rows=[row.split() for row in pathlib.Path('/proc/net/'+protocol).read_text().splitlines()[1:]]
 expected='00000000:'+format(port,'04X');assert any(row[1]==expected and (protocol=='udp' or row[3]=='0A') for row in rows),(protocol,rows)
library=pathlib.Path('/app/.puck-no-music');assert sorted(p.name for p in library.iterdir())==['.tyravex']
marker=root/'tyravex-owner.txt'
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and data['tickRate']==80
else:marker.write_text('persistent owner data')
data['tickRate']=80;data['port']=1;data['isPublic']=True;data['maxPlayers']=99;path.write_text(json.dumps(data))
print('PUCK_SHARED_TCP_UDP_AND_OWNER_PERSISTENCE_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "PUCK_SHARED_TCP_UDP_AND_OWNER_PERSISTENCE_OK") {
		t.Fatal(err, string(output))
	}
	t.Log("PUCK_SHARED_TCP_UDP_AND_OWNER_PERSISTENCE_OK")
}
func verifyPuckNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	output, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}} {{.State.Running}}", containerName(id)).Output()
	if err != nil || strings.TrimSpace(string(output)) != "0 false false" {
		t.Fatal("Puck SIGINT did not finish normally", err, string(output))
	}
	t.Log("PUCK_SIGINT_EXIT_ZERO_NO_OOM_OK")
}
