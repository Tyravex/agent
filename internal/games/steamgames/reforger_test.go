package steamgames

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestReforgerConfigurationEnforcesAllocationsAndProtectsSecrets(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated native configuration acceptance is opt-in")
	}
	script := loadConfigurationScript() + `
import pathlib,json
base=pathlib.Path(tempfile.mkdtemp());target=base/'config.json'
recipe={'configuration':'arma-reforger','variables':[{'name':'SERVER_NAME','default':'Tyravex'},{'name':'MAX_PLAYERS','default':'16'},{'name':'SERVER_PASSWORD','default':''}]}
os.environ.update(TYRAVEX_GAME_HOST_PORT='32170',SERVER_NAME='Friends " test',SERVER_PASSWORD='private-test-value')
target.write_text(json.dumps({'bindPort':1,'publicPort':2,'publicAddress':'old.invalid','gameHostBindPort':3,'rcon':{'port':4},'game':{'scenarioId':'existing-scenario','admins':['existing-admin']}}))
configure_native_game(recipe,base)
result=json.loads(target.read_text())
assert result['bindPort']==32170 and result['publicPort']==32170 and result['a2s']['port']==32171
assert result['bindAddress']=='0.0.0.0' and result['a2s']['address']=='0.0.0.0'
assert 'publicAddress' not in result and 'gameHostBindPort' not in result and 'rcon' not in result
assert result['game']['scenarioId']=='existing-scenario' and result['game']['admins']==['existing-admin']
assert result['game']['password']=='private-test-value' and result['game']['name']=='Friends " test'
assert result['game']['maxPlayers']==16 and stat.S_IMODE(target.stat().st_mode)==0o600
configure_native_game(recipe,base)
for raw in ['{"bindPort":1,"bindPort":2}', '{"game":[]}', '[]']:
 target.write_text(raw)
 try:configure_native_game(recipe,base)
 except SystemExit:pass
 else:raise AssertionError('ambiguous configuration accepted')
target.write_bytes(b'X'*131073)
try:configure_native_game(recipe,base)
except SystemExit:pass
else:raise AssertionError('oversized configuration accepted')
target.unlink();(base/'outside').write_text('must stay unchanged');target.symlink_to(base/'outside')
try:configure_native_game(recipe,base)
except OSError:pass
else:raise AssertionError('configuration symlink followed')
assert (base/'outside').read_text()=='must stay unchanged'
target.unlink();os.mkfifo(target)
try:configure_native_game(recipe,base)
except SystemExit:pass
else:raise AssertionError('configuration FIFO accepted')
target.unlink();os.environ['TYRAVEX_GAME_HOST_PORT']='65535'
try:configure_native_game(recipe,base)
except SystemExit:pass
else:raise AssertionError('query port overflow accepted')
print('REFORGER_CONFIG_OK')
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "256m", "--pids-limit", "32", "--cap-drop", "ALL", "--read-only", "--user", "1000:1000", "--tmpfs", "/tmp:rw,size=64m", "--entrypoint", "python3", RuntimeImage, "-c", script).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "REFORGER_CONFIG_OK") {
		t.Fatalf("unsafe Reforger configuration: %v %s", err, output)
	}
}
