package installation

import (
	"context"
	"errors"
	subsystem "github.com/Tyravex/agent/internal/sftp"
	"strings"
)

// SftpGuard checks a fresh ownership snapshot and rejects writes while runtime or other jobs are active.
func (m *Manager) SftpGuard(owned func(string) bool) func(context.Context, subsystem.Grant) (string, func(), error) {
	return func(ctx context.Context, g subsystem.Grant) (string, func(), error) {
		if owned == nil || !owned(g.ServiceID) || g.NodeID != m.nodeID {
			return "", nil, errors.New("ownership unavailable")
		}
		m.mu.Lock()
		state, known := m.states[g.ServiceID]
		_, busy := m.active[g.ServiceID]
		if !known || !state.Ready || !state.Prepared || state.Configuration == nil || busy || state.TransferID != "" || state.SoftwarePending != "" || state.MinecraftPending != "" || state.DiskExceeded {
			m.mu.Unlock()
			return "", nil, errors.New("service unavailable")
		}
		sessionCtx, cancel := context.WithCancel(ctx)
		m.active[g.ServiceID] = cancel
		m.mu.Unlock()
		release := func() { cancel(); m.mu.Lock(); delete(m.active, g.ServiceID); m.mu.Unlock() }
		if g.DiskBytes != state.DiskMB*1024*1024 {
			release()
			return "", nil, errors.New("quota changed")
		}
		if err := m.ownedContainer(sessionCtx, g.ServiceID); err != nil {
			release()
			return "", nil, err
		}
		if g.Writable {
			running, err := m.command(sessionCtx, "container", "inspect", "--format", "{{.State.Running}}", containerName(g.ServiceID))
			if err != nil || strings.TrimSpace(running) != "false" {
				release()
				return "", nil, errors.New("stop service for SFTP writes")
			}
		}
		return volumeName(g.ServiceID), release, nil
	}
}
