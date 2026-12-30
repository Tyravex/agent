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

func TestNativeSteamStopUsesOnlyReviewedConsoleCommand(t *testing.T) {
	for _, item := range []struct{ key, command string }{
		{"tyravex.counterstrike16.vanilla", "quit"},
		{"tyravex.dontstarvetogether.vanilla", "c_shutdown()"},
	} {
		t.Run(item.key, func(t *testing.T) {
			r, ok := steamgames.Lookup(item.key)
			if !ok {
				t.Fatal("missing reviewed recipe")
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			m := &Manager{run: func(_ context.Context, args ...string) (string, error) {
				if args[0] == "kill" {
					t.Fatal("reviewed console stop must not escalate to a signal")
				}
				return "true", nil
			}}
			if err := m.stopNativeSteamGame(ctx, "test", r); err == nil || err.Error() != "CONSOLE_UNAVAILABLE" {
				t.Fatal(err)
			}
			m.ConfigureConsoleInput(func(_ context.Context, name, input string) error {
				if name != "tyravex-test" || input != item.command {
					t.Fatal(name, input)
				}
				cancel()
				return nil
			})
			if err := m.stopNativeSteamGame(ctx, "test", r); err != context.Canceled {
				t.Fatal(err)
			}
		})
	}
}
