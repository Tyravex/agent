package installation

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

type metricSample struct {
	fingerprint string
	containerID string
	measuredAt  time.Time
	cpu         float64
	memory      any
	generation  uint64
}

func (m *Manager) invalidateMetricSample(id string) {
	m.metricsMu.Lock()
	defer m.metricsMu.Unlock()
	if m.metricGenerations == nil {
		m.metricGenerations = make(map[string]uint64)
	}
	m.metricGenerations[id]++
	delete(m.metricSamples, id)
}

// One bounded batch sampler serves all readers; HTTP reads never wait for Docker stats.
func (m *Manager) RunMetricsSampler(ctx context.Context) {
	timer := time.NewTicker(5 * time.Second)
	defer timer.Stop()
	for {
		check, cancel := context.WithTimeout(ctx, 10*time.Second)
		m.collectMetrics(check)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

func (m *Manager) collectMetrics(ctx context.Context) {
	m.sampleMu.Lock()
	defer m.sampleMu.Unlock()
	m.mu.Lock()
	states := make(map[string]State)
	for id, state := range m.states {
		if state.Ready {
			states[containerName(id)] = state
		}
	}
	m.mu.Unlock()
	if len(states) == 0 {
		return
	}
	m.metricsMu.Lock()
	generation := make(map[string]uint64)
	for _, state := range states {
		generation[state.ServiceID] = m.metricGenerations[state.ServiceID]
	}
	m.metricsMu.Unlock()
	output, err := m.command(ctx, "container", "ls", "--all", "--filter", "label=dev.tyravex.node="+m.nodeID, "--filter", "label=dev.tyravex.managed=true", "--format", "{{json .}}")
	if err != nil {
		return
	}
	containers := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		var row struct{ ID, Names, State string }
		if json.Unmarshal([]byte(line), &row) != nil || row.State != "running" {
			continue
		}
		if _, ok := states[row.Names]; ok {
			containers[row.Names] = row.ID
		}
	}
	names := make([]string, 0, len(containers))
	for name := range containers {
		names = append(names, name)
	}
	for offset := 0; offset < len(names) && ctx.Err() == nil; offset += 64 {
		end := min(offset+64, len(names))
		args := append([]string{"container", "stats", "--no-stream", "--format", "{{json .}}"}, names[offset:end]...)
		output, err = m.command(ctx, args...)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
			var usage struct{ Name, CPUPerc, MemUsage string }
			if json.Unmarshal([]byte(line), &usage) != nil {
				continue
			}
			state, ok := states[usage.Name]
			if !ok || containers[usage.Name] == "" {
				continue
			}
			cpu, err := strconv.ParseFloat(strings.TrimSuffix(usage.CPUPerc, "%"), 64)
			memory := parseMemoryBytes(strings.Split(usage.MemUsage, "/")[0])
			if err != nil || math.IsNaN(cpu) || math.IsInf(cpu, 0) || cpu < 0 || memory == nil {
				continue
			}
			m.metricsMu.Lock()
			if m.metricSamples == nil {
				m.metricSamples = make(map[string]metricSample)
			}
			if m.metricGenerations[state.ServiceID] == generation[state.ServiceID] {
				m.metricSamples[state.ServiceID] = metricSample{fingerprint: state.Fingerprint, containerID: containers[usage.Name], measuredAt: time.Now(), cpu: cpu, memory: memory, generation: generation[state.ServiceID]}
			}
			m.metricsMu.Unlock()
		}
	}
	m.metricsMu.Lock()
	for id := range m.metricSamples {
		if containers[containerName(id)] == "" {
			delete(m.metricSamples, id)
		}
	}
	m.metricsMu.Unlock()
}
