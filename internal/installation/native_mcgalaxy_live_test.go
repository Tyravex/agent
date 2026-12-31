package installation

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func verifyMCGalaxyApplication(t *testing.T, ctx context.Context, m *Manager, id string, port int, again bool) {
	t.Helper()
	script := `import gzip,pathlib,socket,sqlite3,struct,sys
base=pathlib.Path('/app/project');port=int(sys.argv[1]);again=sys.argv[2]=='true'
p=base/'properties/server.properties';assert not p.is_symlink() and p.stat().st_mode&0o777==0o600
text=p.read_text()
for value in ['port = '+str(port),'verify-names = true','verify-lan-ips = true','UseMySQL = false','https://www.classicube.net/heartbeat.jsp']:assert value in text,value
db=sqlite3.connect('file:/app/project/MCGalaxy.db?mode=ro',uri=True);assert db.execute('pragma integrity_check').fetchone()==('ok',)
data=gzip.decompress((base/'levels/main.lvl').read_bytes());sig,x,z,y=struct.unpack('<4H',data[:8]);assert sig==1874 and (x,z,y)==(128,128,64)
note=base/'owner-mcgalaxy-note.txt';props=base/'levels/level properties/main.properties'
if again:assert note.read_text()=='preserve owner data' and 'TYRAVEX_MCGALAXY_SAVED' in props.read_text()
else:note.write_text('preserve owner data')
with socket.create_connection(('127.0.0.1',port),timeout=4) as connection:
 connection.settimeout(4);connection.sendall(b'\x00\x07'+b'TyravexProbe'.ljust(64,b' ')+b'invalid-token'.ljust(64,b' ')+b'\x00')
 raw=b''
 while len(raw)<65:
  part=connection.recv(65-len(raw));assert part;raw+=part
 assert raw[0]==14
print('MCGALAXY_NATIVE_SQLITE_OWNER_AUTH_REJECTION_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "MCGALAXY_NATIVE_SQLITE_OWNER_AUTH_REJECTION_OK") {
		t.Fatalf("native MCGalaxy identity/world check failed: %v %s", err, output)
	}
	for _, line := range []string{"/map main motd TYRAVEX_MCGALAXY_SAVED", "/save main"} {
		if err = m.consoleInput(ctx, containerName(id), line); err != nil {
			t.Fatal(err)
		}
		time.Sleep(300 * time.Millisecond)
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		logs, e := exec.CommandContext(ctx, "docker", "logs", containerName(id)).Output()
		if e == nil && strings.Contains(string(logs), "TYRAVEX_MCGALAXY_SAVED") && strings.Contains(strings.ToLower(string(logs)), "saved") {
			t.Log("MCGALAXY_NATIVE_SQLITE_OWNER_AUTH_REJECTION_OK")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("native MCGalaxy console/save response missing")
}
func verifyMCGalaxyNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode  int
		OOMKilled bool
		Running   bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatal("MCGalaxy normal native exit failed")
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).Output()
	if err != nil || !strings.Contains(string(logs), "Server shutdown completed") {
		t.Fatal("MCGalaxy saved shutdown acknowledgement missing")
	}
	t.Log("MCGALAXY_NATIVE_SAVED_EXIT0_NO_OOM_OK")
}
