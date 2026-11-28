package installation

import (
	"context"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMinecraftInstallAndConfiguredStart(t *testing.T) {
	var calls []string
	run := func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		calls = append(calls, line)
		if strings.Contains(line, "--entrypoint /tyravex-helper") {
			return `{"ok":true,"data":{"installed":true,"startBlockers":[]}}`, nil
		}
		if strings.Contains(line, "{{json .Config.Labels}}") {
			return `{"dev.tyravex.managed":"true","dev.tyravex.service":"service-1","dev.tyravex.node":"node-1"}`, nil
		}
		if strings.Contains(line, "{{.State.Running}}") {
			return "true", nil
		}
		if strings.Contains(line, "--entrypoint du") {
			return "64 /data", nil
		}
		return "", nil
	}
	m, err := NewManager("node-1", "test-key", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(t.TempDir(), "workspace-helper")
	if err = os.WriteFile(helper, []byte("test helper"), 0600); err != nil {
		t.Fatal(err)
	}
	m.workspaceBinary = helper
	m.settleInterval = time.Millisecond
	p := testPayload(t)
	p.Resources.MemoryMB = 2048
	p.Resources.DiskMB = 4096
	p.Variables = []protocol.ServiceInstallVariable{}
	p.Runtime.Image = "eclipse-temurin:21-jre"
	version, entry := "21", "server.jar"
	p.Catalog.Install.Mode = "minecraft"
	p.Catalog.Install.PackageManager = "none"
	p.Catalog.Startup.Mode = "java-jar"
	p.Catalog.Startup.Entrypoint = &entry
	p.Catalog.RuntimeVersion = &version
	p.Project = protocol.ServiceGitProject{Kind: "minecraft", Subdirectory: ".", Version: "1.21.4", URL: "https://piston-data.mojang.com/v1/objects/" + strings.Repeat("a", 40) + "/server.jar", SHA1: strings.Repeat("a", 40), Bytes: 1024, JavaMajor: 21, HostPort: 25570, EULAAccepted: true}
	if err = m.Install(context.Background(), p, map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if !m.states[p.ServiceID].Ready || !m.states[p.ServiceID].Prepared {
		t.Fatal("Minecraft environment was not prepared")
	}
	p.JobID = "start-job"
	if err = m.StartConfigured(context.Background(), p, map[string]string{}, nil); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(calls, "\n")
	for _, required := range []string{"--publish 0.0.0.0:25570:25565/tcp", "--entrypoint java eclipse-temurin:21-jre -Xms128M -XX:MaxRAMPercentage=75.0 -Djna.tmpdir=/run/tyravex-native -Dio.netty.native.workdir=/run/tyravex-native -jar server.jar nogui", "--network bridge", "stop --time 60", "--read-only", "--cpus 1.00"} {
		if !strings.Contains(all, required) {
			t.Fatalf("missing %s", required)
		}
	}
	for _, forbidden := range []string{"--entrypoint npm", "--entrypoint git", "--privileged", "dependencies"} {
		if strings.Contains(all, forbidden) {
			t.Fatalf("unexpected Minecraft command %s", forbidden)
		}
	}
}
