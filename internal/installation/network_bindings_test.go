package installation

import (
	"context"
	"encoding/json"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"testing"
)

func TestSpecificBindAddressPublication(t *testing.T) {
	for _, fixture := range []struct{ ip, expected string }{
		{"", "0.0.0.0:25565:25565/tcp"},
		{"192.168.1.2", "192.168.1.2:25565:25565/tcp"},
		{"2001:db8::1", "[2001:db8::1]:25565:25565/tcp"},
	} {
		value := publishBinding(protocol.ServicePortBinding{Protocol: "tcp", HostPort: 25565, ContainerPort: 25565, HostIP: fixture.ip})
		if value != fixture.expected {
			t.Fatalf("unexpected publication: %s", value)
		}
	}
}

func TestGamePortGroupsRetainOneBindInterface(t *testing.T) {
	payload := protocol.ServiceInstallPayloadV2{Project: protocol.ServiceGitProject{Kind: "steam", HostPort: 2456, HostIP: "192.168.1.2"}}
	bindings := runtimeBindings(payload)
	if len(bindings) != 2 || bindings[0].HostIP != "192.168.1.2" || bindings[1].HostIP != "192.168.1.2" || bindings[1].HostPort != 2457 {
		t.Fatal("UDP group lost its interface", bindings)
	}
	payload.Project.Kind = "minecraft"
	bindings = runtimeBindings(payload)
	if len(bindings) != 1 || bindings[0].Protocol != "tcp" || bindings[0].HostIP != "192.168.1.2" {
		t.Fatal("Minecraft bind lost", bindings)
	}
}

func TestOnlyConcreteBindIPsAreAccepted(t *testing.T) {
	for _, value := range []string{"localhost", "::", "0.0.0.0", "::ffff:127.0.0.1", "fe80::1%eth0", "--privileged", "127.0.0.1:25565"} {
		if protocol.ValidHostIP(value) {
			t.Fatal("unsafe or ambiguous bind accepted", value)
		}
	}
	for _, value := range []string{"", "127.0.0.1", "192.168.1.2", "2001:db8::1"} {
		if !protocol.ValidHostIP(value) {
			t.Fatal("valid bind rejected", value)
		}
	}
}

func TestPublicationChecksActualBindWithoutExposingPrivateAddresses(t *testing.T) {
	for _, actual := range []string{"192.168.1.2", "192.168.1.3", "0.0.0.0"} {
		manager, err := NewManager("node-1", "test-token", t.TempDir(), func(context.Context, ...string) (string, error) {
			return "{\"3000/tcp\":[{\"HostIp\":\"" + actual + "\",\"HostPort\":\"3800\"}]}", nil
		})
		if err != nil {
			t.Fatal(err)
		}
		payload := protocol.ServiceInstallPayloadV2{Network: []protocol.ServicePortBinding{{Name: "http", Protocol: "tcp", ContainerPort: 3000, HostPort: 3800, HostIP: "192.168.1.2"}}}
		manager.states["service-1"] = State{Configuration: &payload}
		ports, valid := manager.publishedPorts(context.Background(), "service-1")
		if !valid || len(ports) != 1 || ports[0].BindMatches != (actual == "192.168.1.2") {
			t.Fatal("bind agreement was incorrect", ports)
		}
		data, _ := json.Marshal(ports)
		var fields []map[string]any
		if json.Unmarshal(data, &fields) != nil || fields[0]["hostIp"] != nil || fields[0]["HostIp"] != nil {
			t.Fatal("private interface exposed")
		}
	}
}
