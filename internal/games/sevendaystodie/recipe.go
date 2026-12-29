// Package sevendaystodie owns the fixed SteamCMD recipe and private control channel.
package sevendaystodie

import (
	_ "embed"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

const AppID = 294420
const RuntimeImage = "tyravex-sevendaystodie-runtime:a42d62fd3bf4-v1"

//go:embed runtime.Dockerfile
var Dockerfile []byte
var identifier = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
var world = regexp.MustCompile(`^[A-Za-z0-9_ -]{1,64}$`)
var branch = regexp.MustCompile(`^(public|latest_experimental|(alpha|v)?[0-9][A-Za-z0-9_.-]{0,62})$`)

func ValidateEnvironment(v map[string]string) error {
	n, err := strconv.Atoi(v["SDTD_MAX_PLAYERS"])
	if err != nil || n < 1 || n > 64 || strings.TrimSpace(v["SDTD_SERVER_NAME"]) == "" || len(v["SDTD_SERVER_NAME"]) > 64 || !identifier.MatchString(v["SDTD_GAME_NAME"]) || !world.MatchString(v["SDTD_WORLD"]) || !branch.MatchString(v["SDTD_BRANCH"]) || len(v["SDTD_PASSWORD"]) > 128 || (v["SDTD_PLATFORM"] != "" && v["SDTD_PLATFORM"] != "epic" && v["SDTD_PLATFORM"] != "steam-only") {
		return errors.New("SEVEN_DAYS_CONFIGURATION_INVALID")
	}
	for _, value := range v {
		if strings.ContainsAny(value, "\r\n\x00") {
			return errors.New("SEVEN_DAYS_CONFIGURATION_INVALID")
		}
	}
	return nil
}

const InstallScript = `set -eu
mkdir -p /app/.steamcmd /app/.steam-home /app/project /app/project/userdata
cp -R /opt/steamcmd/. /app/.steamcmd/
export HOME=/app/.steam-home
/app/.steamcmd/steamcmd.sh +force_install_dir /app/project +login anonymous +app_update 294420 -beta "$SDTD_BRANCH" validate +quit
test -s /app/project/7DaysToDieServer.x86_64
chmod u+x /app/project/7DaysToDieServer.x86_64
`

// The game reads a separate managed XML file; Steam validation never overwrites user settings.
const ConfigureScript = `import os, secrets, tempfile, xml.etree.ElementTree as ET
base='/app/project'
target=base+'/tyravex-serverconfig.xml'
source=target if os.path.exists(target) else base+'/serverconfig.xml'
if os.path.islink(source) or os.path.getsize(source)>2097152: raise SystemExit('SEVEN_DAYS_CONFIG_INVALID')
with open(source,'rb') as f: content=f.read()
if b'<!DOCTYPE' in content.upper() or b'<!ENTITY' in content.upper(): raise SystemExit('SEVEN_DAYS_CONFIG_INVALID')
tree=ET.ElementTree(ET.fromstring(content))
if tree.getroot().tag!='ServerSettings': raise SystemExit('SEVEN_DAYS_CONFIG_INVALID')
private='/app/.sevendaystodie'
if os.path.islink(private): raise SystemExit('SEVEN_DAYS_CONFIG_INVALID')
os.makedirs(private,mode=0o700,exist_ok=True)
os.chmod(private,0o700)
password_file=private+'/telnet-password'
if os.path.islink(password_file): raise SystemExit('SEVEN_DAYS_CONFIG_INVALID')
if not os.path.exists(password_file):
 fd=os.open(password_file,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
 with os.fdopen(fd,'w') as f: f.write(secrets.token_hex(32))
with open(password_file) as f: password=f.read().strip()
# Current releases derive Saves from UserDataFolder; the retired option aborts startup.
for node in list(tree.getroot().findall('property')):
 if node.get('name')=='SaveGameFolder': tree.getroot().remove(node)
settings={'ServerPort':'26900','ServerName':os.environ['SDTD_SERVER_NAME'],'GameName':os.environ['SDTD_GAME_NAME'],'GameWorld':os.environ['SDTD_WORLD'],'ServerMaxPlayerCount':os.environ['SDTD_MAX_PLAYERS'],'ServerPassword':os.environ.get('SDTD_PASSWORD',''),'UserDataFolder':base+'/userdata','TelnetEnabled':'true','TelnetPort':'8081','TelnetPassword':password,'WebDashboardEnabled':'false'}
for name,value in settings.items():
 nodes=[p for p in tree.getroot().findall('property') if p.get('name')==name]
 if len(nodes)>1: raise SystemExit('SEVEN_DAYS_CONFIG_INVALID')
 node=nodes[0] if nodes else ET.SubElement(tree.getroot(),'property',{'name':name})
 node.set('value',value)
fd,temp=tempfile.mkstemp(prefix='.tyravex-config-',dir=base)
try:
 with os.fdopen(fd,'wb') as f: tree.write(f,encoding='utf-8',xml_declaration=True)
 os.replace(temp,target)
finally:
 if os.path.exists(temp): os.unlink(temp)
`

const StartupScript = `export HOME=/app/.steam-home
export SteamAppId=251570
export LD_LIBRARY_PATH=/app/project
cd /app/project
# Epic remains the default. Steam-only is an explicit choice, never an automatic authentication downgrade.
case "${SDTD_PLATFORM:-epic}" in
 epic) set -- ;;
 steam-only) set -- -crossplatform=None -serverplatforms=Steam,LAN -EACEnabled=false -ServerAllowCrossplay=false ;;
 *) echo SEVEN_DAYS_CONFIGURATION_INVALID >&2; exit 1 ;;
esac
exec /app/project/7DaysToDieServer.x86_64 "$@" -quit -batchmode -nographics -dedicated -configfile=/app/project/tyravex-serverconfig.xml -logfile -
`

// Only the container loopback is used; neither credentials nor the telnet port leave the service.
const ConsoleScript = `import socket, sys, time
with open('/app/.sevendaystodie/telnet-password') as f: password=f.read().strip()
command=sys.argv[1]
if not command or len(command)>1024 or any(ord(c)<32 or ord(c)==127 for c in command): raise SystemExit('CONSOLE_INVALID_COMMAND')
s=socket.create_connection(('127.0.0.1',8081),timeout=4)
s.settimeout(0.5)
s.setsockopt(socket.IPPROTO_TCP,socket.TCP_NODELAY,1)
def until(marker):
 result=b''
 deadline=time.monotonic()+4
 while marker not in result.lower() and len(result)<8192 and time.monotonic()<deadline:
  try:
   if hasattr(socket,'TCP_QUICKACK'): s.setsockopt(socket.IPPROTO_TCP,socket.TCP_QUICKACK,1)
   chunk=s.recv(1024)
   if not chunk: break
   result+=chunk
  except socket.timeout: continue
 return result
try:
 if b'password' not in until(b'password').lower(): raise SystemExit('CONSOLE_AUTH_UNAVAILABLE')
 # The native Telnet reader needs a separate empty line to flush a full authentication buffer.
 s.sendall((password+'\r\n').encode())
 time.sleep(0.05)
 s.sendall(b'\r\n')
 login=until(b'end session.')
 if b'logon successful' not in login.lower(): raise SystemExit('CONSOLE_AUTH_UNAVAILABLE')
 s.sendall((command+'\r\n').encode())
 response=b''
 deadline=time.monotonic()+4
 s.settimeout(0.5)
 # Login text and command output can arrive in separate TCP frames, on different game ticks.
 while len(response)<32768 and time.monotonic()<deadline:
  try:
   chunk=s.recv(min(4096,32768-len(response)))
   if not chunk: break
   response+=chunk
  except socket.timeout:
   if response: break
  except ConnectionResetError: break
 print(response.decode('utf-8','replace').replace(password,'[redacted]')[:16000])
finally: s.close()
`
