package installation

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"
)

// runtimeMetrics reads resource usage without helpers, logs or startup preflight.
// Disk usage comes from the existing monitor, so this read never scans the volume.
func (m *Manager) runtimeMetrics(ctx context.Context, state State, running bool) map[string]any {
	data := map[string]any{"running": running, "diskBytes": state.UsedDiskBytes, "metricsFresh": !running}
	if !running {
		data["cpuPercent"], data["memoryBytes"] = 0, 0
	} else {
		m.metricsMu.Lock()
		sample, ok := m.metricSamples[state.ServiceID]
		generation := m.metricGenerations[state.ServiceID]
		m.metricsMu.Unlock()
		if ok && sample.generation == generation && sample.fingerprint == state.Fingerprint && time.Since(sample.measuredAt) < 15*time.Second {
			data["cpuPercent"], data["memoryBytes"] = sample.cpu, sample.memory
			data["metricsFresh"], data["sampledAt"] = true, sample.measuredAt.UTC().Format(time.RFC3339)
		}
	}
	ports, verified, startedAt := m.inspectRuntimeNetwork(ctx, state.ServiceID)
	if running && startedAt != "" {
		data["startedAt"] = startedAt
	}
	data["publishedPorts"], data["portsVerified"] = ports, verified
	data["measuredAt"] = time.Now().UTC().Format(time.RFC3339)
	return data
}

func parseMemoryBytes(value string) any {
	value = strings.TrimSpace(value)
	units := []struct {
		suffix string
		factor float64
	}{
		{"GiB", 1073741824}, {"MiB", 1048576}, {"KiB", 1024}, {"GB", 1e9}, {"MB", 1e6}, {"kB", 1e3}, {"B", 1},
	}
	for _, unit := range units {
		if strings.HasSuffix(value, unit.suffix) {
			number, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(value, unit.suffix)), 64)
			bytes := number * unit.factor
			if err == nil && !math.IsNaN(bytes) && !math.IsInf(bytes, 0) && bytes >= 0 && bytes < float64(math.MaxInt64) {
				return int64(bytes)
			}
			return nil
		}
	}
	return nil
}
