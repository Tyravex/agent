package installation

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"strings"
	"testing"
	"time"
)

func TestPublishedPortsAreBoundedAndExcludePrivateInspectFields(t *testing.T) {
	for _, fixture := range []struct {
		raw   string
		valid bool
		count int
	}{
		{`{"3000/tcp":[{"HostIp":"private-host","HostPort":"3800"}],"2456/udp":[{"HostPort":"2456"}]}`, true, 2},
		{`{}`, true, 0},
		{`{"3000/tcp":[{"HostPort":"80"}]}`, false, 0},
		{`{"bad/tcp":[{"HostPort":"3000"}]}`, false, 0},
		{`{"3000/invalid":[{"HostPort":"3000"}]}`, false, 0},
		{`not-json`, false, 0},
	} {
		manager, err := NewManager("node-1", "fixture-token", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
			if strings.Join(args, " ") != "container inspect --format {{json .HostConfig.PortBindings}}|{{.State.StartedAt}}|{{if .State.Running}}true{{else}}false{{end}} tyravex-service-1" {
				t.Fatal("unexpected inspect fields", args)
			}
			return fixture.raw, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		ports, valid := manager.publishedPorts(context.Background(), "service-1")
		if valid != fixture.valid || len(ports) != fixture.count {
			t.Fatalf("unexpected result for %s: %v %v", fixture.raw, ports, valid)
		}
		encoded, _ := json.Marshal(ports)
		if strings.Contains(string(encoded), "private-host") {
			t.Fatal("private host exposed")
		}
	}
	manager, _ := NewManager("node-1", "fixture-token", t.TempDir(), func(context.Context, ...string) (string, error) { return "", errors.New("unavailable") })
	_, valid := manager.publishedPorts(context.Background(), "service-1")
	if valid {
		t.Fatal("failed inspection was treated as verified")
	}
}

func TestConfiguredStartChangesPortsWithoutChangingRecipeOrVolume(t *testing.T) {
	var calls []string
	manager, err := NewManager("node-1", "fixture-token", t.TempDir(), func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		calls = append(calls, line)
		if strings.Contains(line, "{{json .Config.Labels}}") {
			return `{"dev.tyravex.managed":"true","dev.tyravex.service":"service-1","dev.tyravex.node":"node-1"}`, nil
		}
		if strings.Contains(line, "{{.State.Running}}") {
			return "true", nil
		}
		if strings.Contains(line, "--entrypoint du") {
			return "1 /data", nil
		}
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	manager.settleInterval = time.Millisecond
	payload := testPayload(t)
	manager.states[payload.ServiceID] = State{ServiceID: payload.ServiceID, NodeID: payload.NodeID, Ready: true, Prepared: true, Configuration: &payload, DiskMB: 1024, Fingerprint: "fixture"}
	next := payload
	next.JobID = "next-job"
	next.Network = []protocol.ServicePortBinding{{Name: "http", Protocol: "tcp", HostPort: 3800, ContainerPort: 3000}}
	if err = manager.StartConfigured(context.Background(), next, map[string]string{"TOKEN": "fixture-value"}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(calls, "\n"), "--publish 0.0.0.0:3800:3000/tcp") {
		t.Fatal("mapping not applied")
	}
	if manager.states[payload.ServiceID].Configuration.Network[0].HostPort != 3800 {
		t.Fatal("updated bindings not persisted")
	}
	for _, call := range calls {
		if strings.HasPrefix(call, "volume rm") || strings.Contains(call, "fixture-value") {
			t.Fatal("volume deletion or secret in args")
		}
	}
	next.Runtime.Image = "node:24-bookworm-slim"
	calls = nil
	if err = manager.StartConfigured(context.Background(), next, map[string]string{"TOKEN": "fixture-value"}, nil); err == nil || len(calls) != 0 {
		t.Fatal("recipe change reached Docker")
	}
}
