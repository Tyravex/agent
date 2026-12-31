package installation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Necesse can return zero after an application failure. A normal stop must also
// carry its current-start world-save receipt; old logs cannot confirm a new stop.
func (m *Manager) verifyNecesseShutdown(ctx context.Context, id string) error {
	raw, err := m.command(ctx, "container", "inspect", "--format", "{{json .State}}", containerName(id))
	var state struct {
		Running, OOMKilled bool
		ExitCode           int
		StartedAt          string
	}
	if err != nil || json.Unmarshal([]byte(raw), &state) != nil || state.Running || state.OOMKilled || state.ExitCode != 0 {
		return errors.New("GAME_GRACEFUL_STOP_UNCONFIRMED")
	}
	if _, err := time.Parse(time.RFC3339Nano, state.StartedAt); err != nil {
		return errors.New("GAME_GRACEFUL_STOP_UNCONFIRMED")
	}
	logs, err := m.command(ctx, "logs", "--since", state.StartedAt, "--tail", "200", containerName(id))
	if err != nil || !strings.Contains(logs, "Completed world save before stopping server") || !strings.Contains(logs, "with code: SERVER_STOPPED") || strings.Contains(logs, "Crash outside ticking") {
		return errors.New("GAME_GRACEFUL_STOP_UNCONFIRMED")
	}
	return nil
}
