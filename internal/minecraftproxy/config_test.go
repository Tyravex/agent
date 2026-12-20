package minecraftproxy

import (
	"strings"
	"testing"
)

func settings(engine string) Settings {
	return Settings{Engine: engine, MOTD: "Tyravex network", MaxPlayers: 100, Backends: []Backend{{ServiceID: "backend1", Name: "lobby", Host: "10.0.0.2", Port: 25570}}, Fallback: []string{"lobby"}}
}
func TestProxyManagedSettings(t *testing.T) {
	for _, engine := range []string{"velocity", "bungeecord"} {
		t.Run(engine, func(t *testing.T) {
			s := settings(engine)
			name, data, err := s.Render()
			if err != nil {
				t.Fatal(err)
			}
			body := string(data)
			if name == "" || !strings.Contains(body, "0.0.0.0:25565") || !strings.Contains(body, "10.0.0.2:25570") {
				t.Fatal("missing assigned endpoint", body)
			}
			if engine == "velocity" {
				if !strings.Contains(body, "online-mode = true") || !strings.Contains(body, "player-info-forwarding-mode = \"modern\"") {
					t.Fatal("unsafe forwarding")
				}
			} else if !strings.Contains(body, "online_mode: true") {
				t.Fatal("unsafe authentication")
			}
		})
	}
}
func TestProxyRejectsInvalidConfiguration(t *testing.T) {
	tests := []func(*Settings){func(s *Settings) { s.Engine = "waterfall" }, func(s *Settings) { s.MOTD = "hello\nonline_mode: false" }, func(s *Settings) { s.Backends[0].Name = "try" }, func(s *Settings) { s.Backends[0].Host = "host\nservers:" }, func(s *Settings) { s.Backends[0].Port = 80 }, func(s *Settings) { s.Fallback = []string{"missing"} }, func(s *Settings) { s.Backends = append(s.Backends, s.Backends[0]) }, func(s *Settings) { s.MaxPlayers = 0 }}
	for i, change := range tests {
		s := settings("velocity")
		change(&s)
		if s.Validate() == nil {
			t.Fatalf("accepted mutation %d", i)
		}
	}
}
func TestEmptyProxyCanBePreparedBeforeBackends(t *testing.T) {
	for _, engine := range []string{"velocity", "bungeecord"} {
		s := Settings{Engine: engine, MOTD: "Network", MaxPlayers: 100}
		_, data, err := s.Render()
		if err != nil || !strings.Contains(string(data), "127.0.0.1:9") {
			t.Fatal(engine, err)
		}
	}
}
