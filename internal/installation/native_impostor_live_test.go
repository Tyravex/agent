package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func verifyImpostorApplication(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	script := `import http.client,json,pathlib,sys,socket
port=int(sys.argv[1]);restarted=sys.argv[2]=='true'
c=http.client.HTTPConnection('127.0.0.1',port,timeout=3);c.request('GET','/');r=c.getresponse();assert r.status==200 and b'Impostor is running' in r.read(4096);c.close()
c=http.client.HTTPConnection('127.0.0.1',port,timeout=3);c.request('PUT','/api/games',body=b'');r=c.getresponse();data=json.loads(r.read(4096));assert r.status==200 and data['Port']==port and data['Ip']==16777343;c.close()
base=pathlib.Path('/app/project');p=base/'config.json';config=json.loads(p.read_bytes())
assert config['Server']['PublicIp']=='127.0.0.1' and config['Server']['PublicPort']==port and config['Server']['ListenPort']==port
assert config['HttpServer']['Enabled'] and config['HttpServer']['ListenPort']==port
marker=base/'tyravex-acceptance.txt'
if restarted:assert marker.read_text()=='persistent owner data' and config['AntiCheat']['Enabled'] is True
else:
 marker.write_text('persistent owner data');config['Server']['PublicIp']='192.0.2.1';config['Server']['PublicPort']=1;config['Server']['ListenPort']=1;config['HttpServer']['ListenPort']=1;config['AntiCheat']={'Enabled':True};p.write_text(json.dumps(config))
print('IMPOSTOR_HTTP_CONFIGURATION_AND_PERSISTENCE_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-c", script, strconv.Itoa(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "IMPOSTOR_HTTP_CONFIGURATION_AND_PERSISTENCE_OK") {
		t.Fatal(err, string(output))
	}
	t.Log(strings.TrimSpace(string(output)))
}
