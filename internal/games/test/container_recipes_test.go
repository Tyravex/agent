// These opt-in tests use disposable containers, no host mounts and no account credentials.
package games_test

import (
	"context"
	"fmt"
	"github.com/Tyravex/agent/internal/games/hytale"
	"github.com/Tyravex/agent/internal/games/sevendaystodie"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func container(t *testing.T, image, script string) {
	t.Helper()
	if os.Getenv("TYRAVEX_GAME_CONTAINER_TESTS") != "1" {
		t.Skip("set TYRAVEX_GAME_CONTAINER_TESTS=1 after building the dedicated runtime images")
	}
	name := fmt.Sprintf("tyravex-game-recipe-test-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, "docker", "rm", "--force", name).Run()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "--name", name, "--network", "none", "--memory", "512m", "--pids-limit", "64", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--entrypoint", "python3", image, "-c", script)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated recipe test failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "RECIPE_TEST_OK") {
		t.Fatalf("missing test result: %s", output)
	}
}

func TestSevenDaysConfigurationAndPrivateConsole(t *testing.T) {
	script := `import os, pathlib, xml.etree.ElementTree as ET, socket, threading, subprocess, sys, time
os.makedirs('/app/project',exist_ok=True)
pathlib.Path('/app/project/serverconfig.xml').write_text('<ServerSettings><property name="ServerPort" value="1"/><property name="SaveGameFolder" value="/old"/><property name="CustomSetting" value="keep"/></ServerSettings>')
os.environ.update(SDTD_SERVER_NAME='Friends <&>',SDTD_GAME_NAME='friends',SDTD_WORLD='Navezgane',SDTD_MAX_PLAYERS='8',SDTD_PASSWORD='private-test-value')
exec(` + strconv.Quote(sevendaystodie.ConfigureScript) + `)
config='/app/project/tyravex-serverconfig.xml'
values={p.get('name'):p.get('value') for p in ET.parse(config).getroot().findall('property')}
assert 'SaveGameFolder' not in values
assert values['ServerPort']=='26900' and values['ServerName']=='Friends <&>' and values['CustomSetting']=='keep'
password=pathlib.Path('/app/.sevendaystodie/telnet-password').read_text()
assert len(password)==64 and values['TelnetPassword']==password
assert os.stat('/app/.sevendaystodie/telnet-password').st_mode&0o777==0o600
pathlib.Path(config).write_text('<ServerSettings><property name="ServerPort" value="9999"/></ServerSettings>')
exec(` + strconv.Quote(sevendaystodie.ConfigureScript) + `)
assert ET.parse(config).getroot().find('property').get('value')=='26900'
ready=threading.Event()
errors=[]
def server():
 try:
  with socket.socket() as listener:
   listener.bind(('127.0.0.1',8081));listener.listen(1);ready.set()
   connection,_=listener.accept()
   with connection:
    connection.sendall(b'Welcome to the server\nPa');time.sleep(0.05);connection.sendall(b'ssword:')
    stream=connection.makefile('rb');assert stream.readline().strip().decode()==password
    connection.sendall(b'Logon ');time.sleep(0.05);connection.sendall(b"successful\nPress 'exit' to end session.\n")
    line=stream.readline().strip()
    while not line: line=stream.readline().strip()
    assert line==b'listplayers'
    connection.sendall(b'Total of 0 in the game\n')
 except Exception as error: errors.append(type(error).__name__);ready.set()
thread=threading.Thread(target=server);thread.start();assert ready.wait(2)
result=subprocess.run([sys.executable,'-c',` + strconv.Quote(sevendaystodie.ConsoleScript) + `,'listplayers'],capture_output=True,timeout=10)
thread.join(2)
assert result.returncode==0 and b'Total of 0' in result.stdout and password.encode() not in result.stdout and not errors
pathlib.Path(config).write_text('<!DOCTYPE x [<!ENTITY x "unsafe">]><ServerSettings/>')
try: exec(` + strconv.Quote(sevendaystodie.ConfigureScript) + `)
except SystemExit: pass
else: raise AssertionError('unsafe XML accepted')
print('RECIPE_TEST_OK')
`
	container(t, sevendaystodie.RuntimeImage, script)
}

func TestHytaleExtractionBoundariesAndJava(t *testing.T) {
	script := `import os, pathlib, zipfile, shutil, subprocess, stat
os.makedirs('/app/.hytale',exist_ok=True)
os.environ['TYRAVEX_DISK_MB']='64'
def archive(extra=None):
 shutil.rmtree('/app/project',ignore_errors=True);os.makedirs('/app/project')
 with zipfile.ZipFile('/app/.hytale/game.zip','w') as z:
  z.writestr('Server/HytaleServer.jar',b'fixture-server');z.writestr('Assets.zip',b'fixture-assets')
  if extra: extra(z)
def extract(): return subprocess.run(['python3','/opt/tyravex-hytale-extract.py'],capture_output=True,timeout=10)
archive();assert extract().returncode==0
assert pathlib.Path('/app/project/Server/HytaleServer.jar').read_bytes()==b'fixture-server'
for path in ['../escape','Server/../../escape','/absolute']:
 archive(lambda z:z.writestr(path,b'unsafe'));assert extract().returncode!=0
 assert not pathlib.Path('/app/project/Server/HytaleServer.jar').exists()
archive();pathlib.Path('/app/project/Assets.zip').write_bytes(b'existing')
assert extract().returncode!=0 and pathlib.Path('/app/project/Assets.zip').read_bytes()==b'existing'
assert not pathlib.Path('/app/project/Server/HytaleServer.jar').exists()
def link(z):
 i=zipfile.ZipInfo('Server/link');i.create_system=3;i.external_attr=(stat.S_IFLNK|0o777)<<16;z.writestr(i,'/outside')
archive(link);assert extract().returncode!=0
archive(lambda z:z.writestr('Server/large',b'x'*2*1024*1024));os.environ['TYRAVEX_DISK_MB']='1';assert extract().returncode!=0
version=subprocess.run(['java','-version'],capture_output=True,timeout=10);assert version.returncode==0 and b'25.' in version.stderr
print('RECIPE_TEST_OK')
`
	container(t, hytale.RuntimeImage, script)
}
