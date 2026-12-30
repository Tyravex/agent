package installation

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// A Minecraft status exchange proves application readiness beyond a listening TCP socket.
func verifyNativeMinecraftStatus(t *testing.T, ctx context.Context, id string, port, maximum int, description string) {
	t.Helper()
	script := `import json,socket,struct,sys
port=int(sys.argv[1])
def integer(n):
 result=bytearray()
 while True:
  part=n&127;n>>=7;result.append(part|(128 if n else 0))
  if not n:return bytes(result)
def text(value):
 raw=value.encode();return integer(len(raw))+raw
with socket.create_connection(('127.0.0.1',port),timeout=3) as channel:
 def number():
  value=0
  for index in range(5):
   raw=channel.recv(1);assert raw
   value|=(raw[0]&127)<<(index*7)
   if not raw[0]&128:return value
  raise ValueError('invalid length')
 def read_exact(size):
  assert 0<=size<=65536
  data=b''
  while len(data)<size:
   chunk=channel.recv(size-len(data));assert chunk;data+=chunk
  return data
 handshake=integer(0)+integer(340)+text('localhost')+struct.pack('>H',port)+integer(1)
 channel.sendall(integer(len(handshake))+handshake+b'\x01\x00')
 packet_size=number();assert 1<packet_size<=65536
 assert number()==0
 response=json.loads(read_exact(number()).decode())
 assert response['players']['max']==int(sys.argv[2]) and response['players']['online']==0 and isinstance(response['version']['name'],str)
 if sys.argv[3]:assert sys.argv[3] in json.dumps(response['description'],ensure_ascii=False)
 channel.sendall(b'\x09\x01'+b'tyravex!')
 assert number()==9 and read_exact(9)==b'\x01tyravex!'
print('NATIVE_MINECRAFT_STATUS_OK')
`
	out, err := exec.CommandContext(ctx, "docker", "exec", containerName(id), "python3", "-B", "-c", script, strconv.Itoa(port), strconv.Itoa(maximum), description).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "NATIVE_MINECRAFT_STATUS_OK") {
		t.Fatalf("Minecraft protocol status acceptance failed: %v %s", err, out)
	}
	t.Log("NATIVE_MINECRAFT_STATUS_OK")
}
