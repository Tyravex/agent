package installation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// Rust may terminate its own Unity child with SIGKILL after quit has saved the world.
// Never normalize the raw exit code or classify an arbitrary 137/OOM as successful.
func (m *Manager) verifyRustShutdown(ctx context.Context, id string) error {
	raw, err := m.command(ctx, "container", "inspect", "--format", "{{json .State}}", containerName(id))
	var state struct {
		Running, OOMKilled bool
		ExitCode           int
		StartedAt          string
	}
	if err != nil || json.Unmarshal([]byte(raw), &state) != nil || state.Running || state.OOMKilled || (state.ExitCode != 0 && state.ExitCode != 137) {
		return errors.New("RUST_SHUTDOWN_UNCONFIRMED")
	}
	logs, err := m.command(ctx, "logs", "--since", state.StartedAt, "--tail", "200", containerName(id))
	receipt := "TYRAVEX_RUST_EXIT code=0 oomKillDelta=0"
	if state.ExitCode == 137 {
		receipt = "TYRAVEX_RUST_EXIT code=137 oomKillDelta=0"
	}
	if err != nil || !strings.Contains(logs, "Saving complete") || !strings.Contains(logs, "Server Shutting Down (quit)") || !strings.Contains(logs, receipt) {
		return errors.New("RUST_SHUTDOWN_UNCONFIRMED")
	}
	return nil
}
