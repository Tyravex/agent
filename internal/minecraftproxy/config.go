package minecraftproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

type Backend struct {
	ServiceID string `json:"serviceId"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
}
type Settings struct {
	Engine     string    `json:"engine"`
	MOTD       string    `json:"motd"`
	MaxPlayers int       `json:"maxPlayers"`
	Backends   []Backend `json:"backends"`
	Fallback   []string  `json:"fallback"`
}

// Settings are agent-owned structured data, not a template or executable supplied by an Egg.
func (s Settings) Validate() error {
	invalid := errors.New("PROXY_CONFIGURATION_INVALID")
	if (s.Engine != "velocity" && s.Engine != "bungeecord") || len(s.MOTD) > 1200 || strings.ContainsAny(s.MOTD, "\r\n\x00") || s.MaxPlayers < 1 || s.MaxPlayers > 10000 || len(s.Backends) > 32 || len(s.Fallback) > 32 {
		return invalid
	}
	names, ids := map[string]bool{}, map[string]bool{}
	for _, b := range s.Backends {
		if !regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`).MatchString(b.ServiceID) || !regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`).MatchString(b.Name) || b.Name == "try" || b.Name == "servers" || b.Name == "forced-hosts" || !regexp.MustCompile(`^[A-Za-z0-9.:-]{1,253}$`).MatchString(b.Host) || strings.HasPrefix(b.Host, "-") || b.Port < 1024 || b.Port > 65535 || names[b.Name] || ids[b.ServiceID] {
			return invalid
		}
		names[b.Name], ids[b.ServiceID] = true, true
	}
	seen := map[string]bool{}
	for _, name := range s.Fallback {
		if !names[name] || seen[name] {
			return invalid
		}
		seen[name] = true
	}
	if len(s.Backends) > 0 && len(s.Fallback) == 0 {
		return invalid
	}
	return nil
}
func address(b Backend) string { return net.JoinHostPort(b.Host, strconv.Itoa(b.Port)) }
func (s Settings) Render() (string, []byte, error) {
	if err := s.Validate(); err != nil {
		return "", nil, err
	}
	var out strings.Builder
	fallback := append([]string{}, s.Fallback...)
	if s.Engine == "velocity" {
		fmt.Fprintf(&out, "config-version = \"2.7\"\nbind = \"0.0.0.0:25565\"\nmotd = %s\nshow-max-players = %d\nonline-mode = true\nforce-key-authentication = true\nplayer-info-forwarding-mode = \"modern\"\nforwarding-secret-file = \"forwarding.secret\"\n[servers]\n", strconv.Quote(s.MOTD), s.MaxPlayers)
		for _, b := range s.Backends {
			fmt.Fprintf(&out, "%s = %s\n", b.Name, strconv.Quote(address(b)))
		}
		if len(s.Backends) == 0 {
			out.WriteString("unconfigured = \"127.0.0.1:9\"\n")
			fallback = []string{"unconfigured"}
		}
		encoded, _ := json.Marshal(fallback)
		fmt.Fprintf(&out, "try = %s\n[forced-hosts]\n[advanced]\nlogin-ratelimit = 3000\nconnection-timeout = 5000\nread-timeout = 30000\n[query]\nenabled = false\n", encoded)
		return "velocity.toml", []byte(out.String()), nil
	}
	fmt.Fprintf(&out, "online_mode: true\nip_forward: true\nplayer_limit: %d\nconnection_throttle: 4000\nservers:\n", s.MaxPlayers)
	for _, b := range s.Backends {
		fmt.Fprintf(&out, "  %s:\n    address: %s\n    motd: %s\n    restricted: false\n", b.Name, strconv.Quote(address(b)), strconv.Quote(s.MOTD))
	}
	if len(s.Backends) == 0 {
		out.WriteString("  unconfigured:\n    address: \"127.0.0.1:9\"\n    motd: \"Configure backend services in Tyravex\"\n    restricted: false\n")
		fallback = []string{"unconfigured"}
	}
	encoded, _ := json.Marshal(fallback)
	fmt.Fprintf(&out, "listeners:\n- host: \"0.0.0.0:25565\"\n  motd: %s\n  max_players: %d\n  priorities: %s\n  force_default_server: true\n  query_enabled: false\n  proxy_protocol: false\n  ping_passthrough: false\n", strconv.Quote(s.MOTD), s.MaxPlayers, encoded)
	return "config.yml", []byte(out.String()), nil
}
