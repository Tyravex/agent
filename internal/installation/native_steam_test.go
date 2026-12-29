package installation

import (
	"context"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"strings"
	"testing"
)

func TestNativeSteamIdentityBindings(t *testing.T) {
	p := protocol.ServiceInstallPayloadV2{Egg: protocol.ServiceInstallEgg{Key: "tyravex.americasarmy.provinggrounds"}, Project: protocol.ServiceGitProject{Kind: "steam", AppID: 203300, HostPort: 32000, HostIP: "127.0.0.1"}}
	bindings := runtimeBindings(p)
	if len(bindings) != 3 {
		t.Fatal(bindings)
	}
	for i, b := range bindings {
		if b.HostPort != 32000+i || b.ContainerPort != b.HostPort || b.Protocol != "udp" || b.HostIP != "127.0.0.1" {
			t.Fatal(b)
		}
	}
}
func TestNativeSteamStopNeverImplicitlyKills(t *testing.T) {
	r, _ := steamgames.Lookup("tyravex.americasarmy.provinggrounds")
	var commands []string
	ctx, cancel := context.WithCancel(context.Background())
	manager := &Manager{run: func(_ context.Context, args ...string) (string, error) {
		command := strings.Join(args, " ")
		commands = append(commands, command)
		if len(args) > 0 && args[0] == "kill" {
			cancel()
			return "", nil
		}
		return "true", nil
	}}
	if err := manager.stopNativeSteamGame(ctx, "test", r); err != context.Canceled {
		t.Fatal(err)
	}
	if len(commands) != 2 || !strings.Contains(commands[1], "kill --signal SIGINT") {
		t.Fatal(commands)
	}
	for _, command := range commands {
		if strings.Contains(command, "SIGKILL") || strings.Contains(command, " rm ") {
			t.Fatal("normal stop destroyed state", command)
		}
	}
}
