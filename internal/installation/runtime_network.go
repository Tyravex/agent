package installation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"time"
)

type PublishedPort struct {
	Protocol        string `json:"protocol"`
	ContainerPort   int    `json:"containerPort"`
	HostPort        int    `json:"hostPort"`
	BindMatches     bool   `json:"bindMatches"`
	BindFingerprint string `json:"bindFingerprint,omitempty"`
}

// Report binding agreement without exposing private Docker interface addresses.
func (m *Manager) publishedPorts(ctx context.Context, serviceID string) ([]PublishedPort, bool) {
	ports, verified, _ := m.inspectRuntimeNetwork(ctx, serviceID)
	return ports, verified
}

func (m *Manager) inspectRuntimeNetwork(ctx context.Context, serviceID string) ([]PublishedPort, bool, string) {
	ports := []PublishedPort{}
	m.mu.Lock()
	state := m.states[serviceID]
	m.mu.Unlock()
	expected := map[string]string{}
	if state.Configuration != nil {
		for _, binding := range runtimeBindings(*state.Configuration) {
			expected[binding.Protocol+":"+strconv.Itoa(binding.ContainerPort)+":"+strconv.Itoa(binding.HostPort)] = binding.HostIP
		}
	}
	raw, err := m.command(ctx, "container", "inspect", "--format", "{{json .HostConfig.PortBindings}}|{{.State.StartedAt}}|{{if .State.Running}}true{{else}}false{{end}}", containerName(serviceID))
	if err != nil {
		return ports, false, ""
	}
	startedAt := ""
	stateParts := strings.SplitN(strings.TrimSpace(raw), "|", 3)
	if len(stateParts) == 3 {
		raw = stateParts[0]
		if stateParts[2] == "true" {
			if stamp, err := time.Parse(time.RFC3339Nano, stateParts[1]); err == nil && stamp.After(time.Unix(0, 0)) && !stamp.After(time.Now().Add(5*time.Second)) {
				startedAt = stamp.UTC().Format(time.RFC3339Nano)
			}
		}
	}
	var bindings map[string][]struct {
		HostPort string `json:"HostPort"`
		HostIP   string `json:"HostIp"`
	}
	if json.Unmarshal([]byte(raw), &bindings) != nil || len(bindings) > 32 {
		return ports, false, ""
	}
	for key, mappings := range bindings {
		parts := strings.Split(key, "/")
		if len(parts) != 2 || (parts[1] != "tcp" && parts[1] != "udp") {
			return []PublishedPort{}, false, ""
		}
		container, err := strconv.Atoi(parts[0])
		if err != nil || container < 1 || container > 65535 {
			return []PublishedPort{}, false, ""
		}
		for _, mapping := range mappings {
			host, err := strconv.Atoi(mapping.HostPort)
			if err != nil || host < 1024 || host > 65535 || len(ports) >= 64 {
				return []PublishedPort{}, false, ""
			}
			wanted, known := expected[parts[1]+":"+strconv.Itoa(container)+":"+strconv.Itoa(host)]
			matched := known && bindMatches(wanted, mapping.HostIP)
			fingerprint := ""
			if ip := net.ParseIP(mapping.HostIP); ip != nil {
				hash := sha256.Sum256([]byte(ip.String()))
				fingerprint = hex.EncodeToString(hash[:])
			}
			ports = append(ports, PublishedPort{Protocol: parts[1], ContainerPort: container, HostPort: host, BindMatches: matched, BindFingerprint: fingerprint})
		}
	}
	return ports, true, startedAt
}
