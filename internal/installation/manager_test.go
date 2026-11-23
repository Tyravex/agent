package installation

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"strings"
	"testing"
	"time"
)

func testPayload(t *testing.T) protocol.ServiceInstallPayloadV2 {
	t.Helper()
	var payload protocol.ServiceInstallPayloadV2
	err := json.Unmarshal([]byte(`{"formatVersion":2,"serviceId":"service-1","jobId":"job-1","nodeId":"node-1","egg":{"id":"egg-1","key":"discord","version":"1.0.0"},"runtime":{"image":"node:22-bookworm-slim"},"resources":{"memoryMb":512,"cpuPercent":100,"diskMb":1024},"catalog":{"workingDirectory":"/app","install":{"mode":"nodejs","packageManager":"npm"},"startup":{"mode":"node-file","entrypoint":"src/index.js"},"profileId":null,"runtimeVersion":null},"project":{"repositoryUrl":"https://github.com/example/discord-bot.git","reference":"Master","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","subdirectory":"bot"},"diskPolicy":"MONITORED_STOP","variables":[{"key":"TOKEN","required":true}]}`), &payload)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}
func TestInstallPinnedProjectWithoutPortsOrSecretArguments(t *testing.T) {
	var calls [][]string
	var staged string
	run := func(ctx context.Context, args ...string) (string, error) {
		calls = append(calls, append([]string{}, args...))
		line := strings.Join(args, " ")
		if strings.Contains(line, "rev-parse HEAD") {
			return strings.Repeat("a", 40), nil
		}
		if strings.Contains(line, "{{.State.Running}}") {
			return "true", nil
		}
		if strings.Contains(line, " --entrypoint du ") {
			return "12 /data", nil
		}
		if strings.Contains(line, "{{json .Config.Labels}}") {
			return `{"dev.tyravex.managed":"true","dev.tyravex.service":"service-1","dev.tyravex.node":"node-1"}`, nil
		}
		for i, arg := range args {
			if arg == "--env-file" {
				staged = args[i+1]
				data, err := os.ReadFile(staged)
				if err != nil || string(data) != "TOKEN=private-value\n" {
					t.Fatal("environment staging is invalid")
				}
			}
		}
		return "", nil
	}
	m, err := NewManager("node-1", "node-secret", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	m.settleInterval = time.Millisecond
	if err = m.Install(context.Background(), testPayload(t), map[string]string{"TOKEN": "private-value"}); err != nil {
		t.Fatal(err)
	}
	if staged == "" {
		t.Fatal("missing environment staging")
	}
	if _, err = os.Stat(staged); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("environment file retained")
	}
	all := ""
	for _, args := range calls {
		line := strings.Join(args, " ")
		all += line + "\n"
		if strings.Contains(line, "private-value") {
			t.Fatal("secret in command arguments")
		}
		for _, arg := range args {
			if arg == "--publish" || arg == "-p" || arg == "--privileged" {
				t.Fatal("unexpected exposure")
			}
		}
	}
	for _, expected := range []string{"fetch --depth=1 --no-tags origin " + strings.Repeat("a", 40), "--workdir /app/project/bot", "--read-only", "--user 1000:1000", "--entrypoint node node:22-bookworm-slim src/index.js"} {
		if !strings.Contains(all, expected) {
			t.Fatalf("missing %s", expected)
		}
	}
	stored, err := m.store.loadAll("node-1")
	if err != nil || !stored["service-1"].Ready {
		t.Fatal("completed state missing")
	}
	if strings.Contains(stored["service-1"].Fingerprint, "private-value") {
		t.Fatal("secret stored")
	}
}
func TestInstallRejectsWrongNodeAndPreservesExistingVolumes(t *testing.T) {
	calls := 0
	m, err := NewManager("node-1", "node-secret", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
		calls++
		if args[0] == "volume" {
			return "tyravex-data-service-1", nil
		}
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	p := testPayload(t)
	p.NodeID = "other-node"
	if m.Install(context.Background(), p, map[string]string{"TOKEN": "value"}) == nil || calls != 0 {
		t.Fatal("wrong node caused effects")
	}
	p.NodeID = "node-1"
	if m.Install(context.Background(), p, map[string]string{"TOKEN": "value"}) == nil || calls != 2 {
		t.Fatal("existing volume was not preserved")
	}
}
func TestDiskLimitStopsOwnedServiceAndKeepsState(t *testing.T) {
	stopped := false
	m, err := NewManager("node-1", "node-secret", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		if strings.Contains(line, "--entrypoint du") {
			return "2049 /data", nil
		}
		if strings.Contains(line, "{{json .Config.Labels}}") {
			return `{"dev.tyravex.managed":"true","dev.tyravex.service":"service-1","dev.tyravex.node":"node-1"}`, nil
		}
		if strings.HasPrefix(line, "container stop") {
			stopped = true
		}
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = m.setState(State{ServiceID: "service-1", NodeID: "node-1", DiskMB: 1, Fingerprint: "test", Ready: true}); err != nil {
		t.Fatal(err)
	}
	if m.checkDisk(context.Background(), "service-1") == nil {
		t.Fatal("limit was ignored")
	}
	if err = m.Stop(context.Background(), "service-1"); err != nil || !stopped {
		t.Fatal("owned container not stopped")
	}
	if !m.states["service-1"].DiskExceeded || !m.states["service-1"].Ready {
		t.Fatal("monitor overwrote installation state")
	}
	if m.Start(context.Background(), "service-1") == nil {
		t.Fatal("over-limit service started")
	}
}
func TestOwnedLifecycleRejectsForeignContainer(t *testing.T) {
	m, err := NewManager("node-1", "node-secret", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
		if args[1] != "inspect" {
			t.Fatal("unexpected Docker effect")
		}
		return `{"dev.tyravex.node":"other"}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.Stop(context.Background(), "service-1") == nil {
		t.Fatal("foreign container accepted")
	}
}
