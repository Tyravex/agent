package installation

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func verifyOpenRCT2Application(t *testing.T, ctx context.Context, m *Manager, id string, port int, again bool) {
	t.Helper()
	once, inspectErr := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.Config.StdinOnce}}", containerName(id)).Output()
	if inspectErr != nil || strings.TrimSpace(string(once)) != "false" {
		t.Fatal("application stdin closes after first attach")
	}
	script := `import socket,struct,json,pathlib,sys,stat
port=int(sys.argv[1]);again=sys.argv[2]=='true'
with socket.create_connection(('127.0.0.1',port),timeout=4) as s:
 s.settimeout(4);s.sendall(struct.pack('!HI',4,9))
 def read(count):
  value=b''
  while len(value)<count:
   part=s.recv(count-len(value));assert part;value+=part
  return value
 size=struct.unpack('!H',read(2))[0];assert 4<size<32768
 body=read(size);assert struct.unpack('!I',body[:4])[0]==9
 info=json.loads(body[4:].split(b'\0',1)[0])
 assert info['requiresPassword'] is True and info['dedicated'] is True and info['maxPlayers']==8 and info['players']==0 and info['version']=='0.5.8-0',info
p=pathlib.Path('/app/project/userdata/config.ini')
assert not p.is_symlink() and p.stat().st_mode&0o777==0o600
text=p.read_text();assert 'isolated-openrct2-1234' in text and 'default_port = '+str(port) in text
park=pathlib.Path('/app/project/userdata/save/managed.park');note=pathlib.Path('/app/project/owner-openrct2-note.txt')
if again:
 assert park.is_file() and not park.is_symlink() and 100<park.stat().st_size<64*1024**2
 assert note.read_text()=='preserve owner data' and 'autosave_amount = 9' in text
else:
 assert not park.exists();note.write_text('preserve owner data');p.write_text(text.replace('autosave_amount = 5','autosave_amount = 9'))
print('OPENRCT2_GAMEINFO_PRIVATE_CONFIG_OWNER_OK')
`
	output, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.FormatBool(again)).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "OPENRCT2_GAMEINFO_PRIVATE_CONFIG_OWNER_OK") {
		t.Fatalf("OpenRCT2 actual server-info/private park check failed: %v %s", err, output)
	}
	args, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .Config.Cmd}}", containerName(id)).Output()
	if err != nil || strings.Contains(string(args), "isolated-openrct2-1234") {
		t.Fatal("joining secret leaked to arguments")
	}
	if err = sendOpenRCT2ProbeInputs(ctx, m, id); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		raw, e := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
		if e != nil || strings.Contains(string(raw), "isolated-openrct2-1234") {
			t.Fatal("joining secret leaked to logs")
		}
		// A separate response line proves native execution, not just the PTY's echoed input.
		if strings.Contains(string(raw), "\r\nTYRAVEX_OPENRCT2_APPLICATION_ACK") && strings.Contains(string(raw), "\r\nTYRAVEX_OPENRCT2_SECOND_INPUT") && strings.Contains(string(raw), "\r\nTYRAVEX_OPENRCT2_THIRD_INPUT") {
			t.Log("OPENRCT2_GAMEINFO_PRIVATE_CONFIG_OWNER_OK")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("OpenRCT2 application stdin response missing")
}
func verifyOpenRCT2NormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		ExitCode  int
		OOMKilled bool
		Running   bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatalf("OpenRCT2 saved native exit failed: %v %s", err, raw)
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).CombinedOutput()
	if err != nil || !strings.Contains(string(logs), "NATIVE_OPENRCT2_SAVE_CONFIRMED") || !strings.Contains(string(logs), "finish openrct2 loop") {
		t.Fatal("OpenRCT2 save acknowledgement/normal loop close missing")
	}
	t.Log("OPENRCT2_ACKNOWLEDGED_SAVE_EXIT0_NO_OOM_OK")
}

func sendOpenRCT2ProbeInputs(ctx context.Context, m *Manager, id string) error {
	for _, response := range []string{"TYRAVEX_OPENRCT2_APPLICATION_ACK", "TYRAVEX_OPENRCT2_SECOND_INPUT", "TYRAVEX_OPENRCT2_THIRD_INPUT"} {
		if err := m.consoleInput(ctx, containerName(id), "echo "+response); err != nil {
			return err
		}
		found := false
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			raw, err := exec.CommandContext(ctx, "docker", "logs", containerName(id)).Output()
			if err != nil {
				return err
			}
			if strings.Contains(string(raw), "\r\n"+response) {
				found = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !found {
			return fmt.Errorf("native input response missing: %s", response)
		}
	}
	return nil
}
