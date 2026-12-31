package installation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// Real UDP transport and retained SQLite world data are required in each lifecycle.
func verifyLuantiApplication(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	script := `import pathlib,socket,stat,sys
port=int(sys.argv[1])
with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as channel:
 channel.settimeout(2);channel.sendto(bytes.fromhex('4f457403000000'),('127.0.0.1',port));reply=channel.recv(2048)
 assert reply[:4]==bytes.fromhex('4f457403') and len(reply)>=13
 # Close only this unauthenticated transport probe; no player account is created.
 channel.sendto(bytes.fromhex('4f4574030000000003'),('127.0.0.1',port))
root=pathlib.Path('/app/project/luanti');config=root/'minetest.conf';raw=config.read_text();world=root/'world';marker=world/'tyravex-owner.txt'
assert 'port = '+str(port)+'\n' in raw and 'server_name = Tyravex Luanti\n' in raw and 'max_users = 8\n' in raw
assert stat.S_IMODE(config.stat().st_mode)==0o600
assert (world/'world.mt').is_file() and (world/'map.sqlite').is_file()
if sys.argv[2]=='true':assert marker.read_text()=='persistent owner data' and 'fixed_map_seed = 123456\n' in raw
else:marker.write_text('persistent owner data');raw+='fixed_map_seed = 123456\n'
config.write_text(raw.replace('port = '+str(port)+'\n','port = 1\n'))
assert not (root/'bin/minetestserver').exists()
print('LUANTI_PROTOCOL_WORLD_AND_ALLOCATION_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, fmt.Sprint(port), fmt.Sprint(restarted)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "LUANTI_PROTOCOL_WORLD_AND_ALLOCATION_OK") {
		t.Fatalf("Luanti acceptance: %v %s", err, output)
	}
	t.Log("LUANTI_PROTOCOL_WORLD_AND_ALLOCATION_OK")
}
func verifyLuantiNormalExit(t *testing.T, ctx context.Context, id string) {
	verifyNanoLimboNormalExit(t, ctx, id)
	t.Log("LUANTI_CLEAN_NORMAL_EXIT_OK")
}
