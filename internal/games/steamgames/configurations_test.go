package steamgames

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestBarotraumaConfigurationContainer(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker configuration acceptance is opt-in")
	}
	script := configurationScript + `
import pathlib, json
base=pathlib.Path(tempfile.mkdtemp())
recipe={'configuration':'barotrauma','variables':[{'name':'SERVER_NAME','default':'Tyravex'},{'name':'MAX_PLAYERS','default':'16'},{'name':'SERVER_PASSWORD','default':''}]}
os.environ.update(TYRAVEX_GAME_HOST_PORT='32170',SERVER_NAME='Friends <&>',SERVER_PASSWORD='private-test-value')
path=base/'serversettings.xml'
path.write_text('<serversettings port="1" queryport="2" MaxPlayers="1" ServerName="Old name" custom="keep"/>')
configure_native_game(recipe,base)
result=ET.parse(path).getroot()
assert result.get('port')=='32170' and result.get('queryport')=='32171'
assert result.get('MaxPlayers')=='16' and result.get('ServerName')=='Friends <&>'
assert result.get('custom')=='keep' and result.get('name')=='Friends <&>'
assert result.get('password')=='private-test-value' and result.get('enableupnp')=='false'
assert stat.S_IMODE(path.stat().st_mode)==0o600
path.unlink();(base/'outside.xml').write_text('<ServerSettings/>');path.symlink_to(base/'outside.xml')
try: configure_native_game(recipe,base)
except OSError: pass
else: raise AssertionError('configuration symlink followed')
path.unlink();path.write_text('<!DOCTYPE x [<!ENTITY x "boom">]><ServerSettings/>')
try: configure_native_game(recipe,base)
except SystemExit: pass
else: raise AssertionError('XML entity declaration accepted')
print('CONFIGURATION_TEST_OK')
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "256m", "--pids-limit", "32", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--read-only", "--user", "1000:1000", "--tmpfs", "/tmp:rw,size=64m", "--entrypoint", "python3", RuntimeImage, "-c", script)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated configuration test: %v %s", err, output)
	}
}
