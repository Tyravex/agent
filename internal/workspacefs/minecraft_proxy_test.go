package workspacefs

import (
	"github.com/Tyravex/agent/internal/minecraftproxy"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestProxySecretRemainsStable(t *testing.T) {
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		t.Skip("requires helper ownership privileges; covered by the isolated Docker proxy proof")
	}
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	s := &minecraftproxy.Settings{Engine: "velocity", MOTD: "Network", MaxPlayers: 100}
	if err = configureMinecraftProxy(root, s); err != nil {
		t.Fatal(err)
	}
	first, _ := root.ReadFile("forwarding.secret")
	if len(first) != 64 {
		t.Fatal("invalid secret size")
	}
	s.MOTD = "Edited"
	if err = configureMinecraftProxy(root, s); err != nil {
		t.Fatal(err)
	}
	second, _ := root.ReadFile("forwarding.secret")
	if string(first) != string(second) {
		t.Fatal("secret rotated during a configuration edit")
	}
	if _, err = root.Stat("velocity.toml"); err != nil {
		t.Fatal(err)
	}
	if err = root.WriteFile("forwarding.secret", []byte("short"), 0600); err != nil {
		t.Fatal(err)
	}
	if configureMinecraftProxy(root, s) == nil {
		t.Fatal("accepted malformed stored secret")
	}
	_ = filepath.Base(directory)
}
