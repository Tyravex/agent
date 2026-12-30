package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// Query the real application, not only Docker's port publication or the process table.
func verifyCS2DApplication(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	script := `import pathlib,socket,struct,sys,time
port=int(sys.argv[1]);restarted=sys.argv[2]=='true'
request=bytes([1,0,250])+struct.pack('<I',12345678)
with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as channel:
 channel.settimeout(2)
 for attempt in range(5):
  channel.sendto(request,('127.0.0.1',port))
  try:
   response,_=channel.recvfrom(1024)
   if response==request:break
  except socket.timeout:pass
 else:raise AssertionError('CS2D application ping failed')
root=pathlib.Path('/app/project');config=(root/'sys/server.cfg').read_text()
assert config.count('sv_hostport ')==1 and 'sv_hostport '+str(port) in config and 'sv_lan 1' in config
assert (root/'maps/de_dust2.map').stat().st_size>0
marker=root/'sys/tyravex-acceptance.txt'
if restarted:assert marker.read_text()=='persisted owner data'
else:marker.write_text('persisted owner data')
print('CS2D_APPLICATION_PING_AND_PERSISTENCE_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-c", script, strconv.Itoa(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "CS2D_APPLICATION_PING_AND_PERSISTENCE_OK") {
		t.Fatalf("CS2D application acceptance: %v %s", err, output)
	}
	t.Log(strings.TrimSpace(string(output)))
}
