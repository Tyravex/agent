package installation

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

func (m *Manager) checkDisk(ctx context.Context, id string) error {
	m.mu.Lock()
	state, exists := m.states[id]
	m.mu.Unlock()
	if !exists {
		return errors.New("service has no managed storage record")
	}
	args := append([]string{"container", "run", "--rm", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--memory", "64m", "--pids-limit", "32", "--user", "1000:1000"}, m.labels(id)...)
	args = append(args, "--mount", "type=volume,source="+volumeName(id)+",target=/data,readonly", "--entrypoint", "du", m.scannerImage, "-sk", "/data")
	output, err := m.command(ctx, args...)
	if err != nil {
		return err
	}
	parts := strings.Fields(output)
	if len(parts) < 1 {
		return errors.New("disk usage measurement unavailable")
	}
	used, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || used < 0 {
		return errors.New("invalid disk usage measurement")
	}
	_ = m.updateState(id, func(current *State) error { bytes := used * 1024; current.UsedDiskBytes = &bytes; return nil })
	if used > state.DiskMB*1024 {
		_ = m.updateState(id, func(current *State) error { current.DiskExceeded = true; return nil })
		m.mu.Lock()
		cancel := m.active[id]
		m.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		return errors.New("SERVICE_DISK_LIMIT_EXCEEDED")
	}
	if state.DiskExceeded {
		if err := m.updateState(id, func(current *State) error { current.DiskExceeded = false; return nil }); err != nil {
			return err
		}
	}
	return nil
}

// RunMonitor enforces the explicitly selected monitored-stop policy. It is not a filesystem quota.
func (m *Manager) RunMonitor(ctx context.Context) {
	timer := time.NewTicker(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			m.mu.Lock()
			ids := make([]string, 0, len(m.states))
			for id := range m.states {
				ids = append(ids, id)
			}
			m.mu.Unlock()
			for _, id := range ids {
				check, cancel := context.WithTimeout(ctx, 20*time.Second)
				err := m.checkDisk(check, id)
				cancel()
				if err != nil {
					m.mu.Lock()
					abort := m.active[id]
					m.mu.Unlock()
					if abort != nil {
						abort()
					}
					stop, finish := context.WithTimeout(ctx, 15*time.Second)
					_ = m.Stop(stop, id)
					finish()
				}
			}
		}
	}
}
