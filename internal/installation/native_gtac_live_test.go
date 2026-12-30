package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func verifyGTACApplication(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	script := `import http.client,pathlib,sys,xml.etree.ElementTree as ET
port=int(sys.argv[1]);restarted=sys.argv[2]=='true'
channel=http.client.HTTPConnection('127.0.0.1',port,timeout=3)
channel.request('GET','/tyravex-acceptance-missing')
response=channel.getresponse();assert response.status in (200,400,403,404);channel.close()
base=pathlib.Path('/app/project');root=ET.fromstring((base/'server.xml').read_bytes())
assert root.findtext('port')==str(port) and root.findtext('httpport')==str(port)
assert root.findtext('serverbrowser')=='false' and root.findtext('rcon')=='false'
assert root.find('resources/resource').get('src')=='freeroam'
marker=base/'resources/tyravex-acceptance.txt'
if restarted:assert marker.read_text()=='persisted owner data'
else:marker.write_text('persisted owner data')
print('GTAC_HTTP_CONFIGURATION_AND_PERSISTENCE_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-c", script, strconv.Itoa(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "GTAC_HTTP_CONFIGURATION_AND_PERSISTENCE_OK") {
		t.Fatalf("GTA Connected application acceptance: %v %s", err, output)
	}
	t.Log(strings.TrimSpace(string(output)))
}
