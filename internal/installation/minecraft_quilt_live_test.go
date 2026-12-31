package installation

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func quiltVolumeCommand(t *testing.T, ctx context.Context, id, script string) string {
	t.Helper()
	out, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "--memory", "32m", "--cpus", "0.1", "--read-only", "--label", "dev.tyravex.node="+id, "--mount", "type=volume,source="+volumeName(id)+",target=/data", "busybox:1.37", "sh", "-ec", script).CombinedOutput()
	if err != nil {
		t.Fatalf("owned Quilt fixture: %v %s", err, out)
	}
	return string(out)
}

// Keep the real acceptance small; these are fixture settings, not product defaults.
func prepareQuiltAcceptance(t *testing.T, ctx context.Context, id string) {
	quiltVolumeCommand(t, ctx, id, `cd /data/project; printf '\nview-distance=2\nsimulation-distance=2\nlevel-seed=1\nmax-tick-time=-1\n' >> server.properties`)
}

func quiltVarint(value int) []byte {
	out := []byte{}
	for {
		b := byte(value & 127)
		value >>= 7
		if value != 0 {
			b |= 128
		}
		out = append(out, b)
		if value == 0 {
			return out
		}
	}
}
func quiltReadVarint(r io.ByteReader) (int, error) {
	value := 0
	for shift := 0; shift < 35; shift += 7 {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		value |= int(b&127) << shift
		if b&128 == 0 {
			return value, nil
		}
	}
	return 0, fmt.Errorf("oversized varint")
}
func quiltStatus(port int) error {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	packet := append([]byte{0}, quiltVarint(772)...)
	host := []byte("localhost")
	packet = append(packet, byte(len(host)))
	packet = append(packet, host...)
	packet = binary.BigEndian.AppendUint16(packet, uint16(port))
	packet = append(packet, 1)
	if _, err = conn.Write(append(quiltVarint(len(packet)), packet...)); err != nil {
		return err
	}
	if _, err = conn.Write([]byte{1, 0}); err != nil {
		return err
	}
	reader := bufio.NewReader(conn)
	length, err := quiltReadVarint(reader)
	if err != nil || length < 2 || length > 65536 {
		return fmt.Errorf("invalid status length: %d %v", length, err)
	}
	body := make([]byte, length)
	if _, err = io.ReadFull(reader, body); err != nil {
		return err
	}
	if body[0] != 0 {
		return fmt.Errorf("unexpected packet")
	}
	payload := bufio.NewReader(strings.NewReader(string(body[1:])))
	size, err := quiltReadVarint(payload)
	if err != nil || size < 2 || size > 65536 {
		return fmt.Errorf("invalid status body")
	}
	raw := make([]byte, size)
	if _, err = io.ReadFull(payload, raw); err != nil {
		return err
	}
	var status struct {
		Version struct {
			Name string `json:"name"`
		} `json:"version"`
		Players struct {
			Max int `json:"max"`
		} `json:"players"`
	}
	if json.Unmarshal(raw, &status) != nil || status.Version.Name == "" || status.Players.Max < 1 {
		return fmt.Errorf("invalid Minecraft response")
	}
	return nil
}
func verifyQuiltAcceptance(t *testing.T, ctx context.Context, id string, port int, restarted bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Minute)
	var err error
	for time.Now().Before(deadline) {
		err = quiltStatus(port)
		if err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		t.Fatal("Quilt TCP readiness", err)
	}
	script := `cd /data/project; test -s world/level.dat; test -s libraries/tyravex/quilt/minecraft-server.jar; grep -Fx 'serverJar=libraries/tyravex/quilt/minecraft-server.jar' quilt-server-launcher.properties; `
	if restarted {
		script += `test "$(cat quilt-owner.txt)" = 'retained-owner-data'; `
	} else {
		script += `printf retained-owner-data > quilt-owner.txt; `
	}
	script += fmt.Sprintf(`grep -Fx 'server-port=%d' server.properties; sed -i 's/^server-port=.*/server-port=1/' server.properties; echo QUILT_TCP_WORLD_PERSISTENCE_PORT_OK`, 25565)
	out := quiltVolumeCommand(t, ctx, id, script)
	if !strings.Contains(out, "QUILT_TCP_WORLD_PERSISTENCE_PORT_OK") {
		t.Fatal(out)
	}
	t.Log("QUILT_TCP_WORLD_PERSISTENCE_PORT_OK", restarted)
}

// Normal Quilt stops use the fixed Minecraft command and must finish saving before exit.
func verifyQuiltNormalExit(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).Output()
	var state struct {
		Running   bool
		ExitCode  int
		OOMKilled bool
	}
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		t.Fatalf("Quilt stop state: %v %s", err, raw)
	}
	logs, err := exec.CommandContext(ctx, "docker", "logs", "--tail", "100", containerName(id)).CombinedOutput()
	if err != nil || !strings.Contains(string(logs), "All dimensions are saved") {
		t.Fatalf("Quilt did not finish saving its world: %v %s", err, logs)
	}
	t.Log("QUILT_WORLD_SAVED_NO_OOM_NORMAL_EXIT", state.ExitCode)
}
