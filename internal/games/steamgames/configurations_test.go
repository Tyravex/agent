package steamgames

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestNativeGameConfigurationContainer(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker configuration acceptance is opt-in")
	}
	script := loadConfigurationScript() + `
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
path.write_bytes('<!DOCTYPE x [<!ENTITY x "boom">]><ServerSettings/>'.encode('utf-16'))
try: configure_native_game(recipe,base)
except (SystemExit,UnicodeError): pass
else: raise AssertionError('alternate encoding bypassed XML declaration check')
craft=base/'craft';craft.mkdir()
recipe={'configuration':'craftopia','variables':[{'name':'MAX_PLAYERS','default':'7'}]}
path=craft/'ServerSetting.ini'
(craft/'DefaultServerSetting.ini').write_text('[CreativeModeSetting]\nquickCraft=1\n[GameWorld]\nenemyPoolSizeRate=1\n')
path.write_text('[GameWorld]\nname=ExistingWorld\n[Host]\nport=1\nPORT=2\nserverPassword=12345678\nusePassword=1\n[Save]\nsavePath=/tmp/outside\n')
configure_native_game(recipe,craft)
result=configparser.ConfigParser(interpolation=None);result.read(path)
assert result['Host']['port']=='32170' and result['Host']['maxPlayerNumber']=='7'
assert result['GameWorld']['name']=='ExistingWorld' and result['GameWorld']['enemyPoolSizeRate']=='1'
assert result['CreativeModeSetting']['quickCraft']=='1'
assert result['Host']['serverPassword']=='12345678' and result['Host']['usePassword']=='1'
assert result['Save']['savePath']=='DedicatedServerSave/' and stat.S_IMODE(path.stat().st_mode)==0o600
configure_native_game(recipe,craft)
path.write_text('[host]\nport=1\n[save]\nsavepath=/tmp/old\n')
configure_native_game(recipe,craft)
result=configparser.ConfigParser();result.read(path)
assert result['Host']['port']=='32170' and result['Save']['savePath']=='DedicatedServerSave/'
path.write_text('[Host]\nport=1\n[host]\nport=2\n')
try: configure_native_game(recipe,craft)
except SystemExit: pass
else: raise AssertionError('ambiguous INI sections accepted')
path.unlink();os.mkfifo(path)
try: configure_native_game(recipe,craft)
except SystemExit: pass
else: raise AssertionError('nonregular settings accepted')
path.unlink();path.symlink_to(base/'outside.xml')
try: configure_native_game(recipe,craft)
except OSError: pass
else: raise AssertionError('INI symlink followed')
path.unlink();path.write_bytes(b'X'*131073)
try: configure_native_game(recipe,craft)
except SystemExit: pass
else: raise AssertionError('oversized settings accepted')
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

func loadConfigurationScript() string {
	// The entire handler set is embedded at build time and evaluated before launch.
	entries, err := configurationFiles.ReadDir("configuration")
	if err != nil {
		panic(err)
	}
	var script strings.Builder
	for _, entry := range entries {
		data, err := configurationFiles.ReadFile("configuration/" + entry.Name())
		if err != nil {
			panic(err)
		}
		script.Write(data)
		script.WriteByte('\n')
	}
	return script.String()
}

func TestSelectedNativeConfigurationLaunchers(t *testing.T) {
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("isolated Docker configuration acceptance is opt-in")
	}
	for _, mode := range []string{"", "barotrauma", "craftopia"} {
		t.Run(mode, func(t *testing.T) {
			prefix := strings.TrimSuffix(LauncherFor(Recipe{Configuration: mode}), launchScript)
			script := prefix + `
import pathlib, tempfile, os
os.environ.update(TYRAVEX_GAME_HOST_PORT='32170')
base=pathlib.Path(tempfile.mkdtemp())
recipe={'variables':[{'name':'SERVER_NAME','default':'Friends'},{'name':'MAX_PLAYERS','default':'7'},{'name':'SERVER_PASSWORD','default':''}]}
configure_native_game(recipe,base)
`
			if mode == "barotrauma" {
				script += "assert (base/'serversettings.xml').is_file()\n"
			}
			if mode == "craftopia" {
				script += "assert (base/'ServerSetting.ini').is_file()\n"
			}
			if mode == "" {
				script += "assert not list(base.iterdir())\n"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "256m", "--pids-limit", "32", "--cap-drop", "ALL", "--read-only", "--user", "1000:1000", "--tmpfs", "/tmp:rw,size=64m", "--entrypoint", "python3", RuntimeImage, "-c", script).CombinedOutput()
			if err != nil {
				t.Fatalf("selected configuration launcher failed: %v %s", err, output)
			}
		})
	}
}
