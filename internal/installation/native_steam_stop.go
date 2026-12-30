package installation

import (
	"context"
	"errors"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"strings"
	"time"
)

// A normal stop never escalates to SIGKILL when a game is still saving its data.
func (m *Manager) stopNativeSteamGame(ctx context.Context, id string, recipe steamgames.Recipe) error {
	return m.stopNativeGame(ctx, id, recipe.StopSignal, recipe.StopCommand, recipe.StopTimeoutSeconds)
}

func (m *Manager) stopNativeGame(ctx context.Context, id, signal, command string, timeout int) error {
	running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
	if err != nil {
		return err
	}
	if strings.TrimSpace(running) != "true" {
		return nil
	}
	if command != "" {
		// Reviewed games save through their fixed application command instead of an OS signal.
		if m.consoleInput == nil {
			return errors.New("CONSOLE_UNAVAILABLE")
		}
		if err = m.consoleInput(ctx, containerName(id), command); err != nil {
			return err
		}
	} else if _, err = m.command(ctx, "kill", "--signal", signal, containerName(id)); err != nil {
		return err
	}
	deadline := time.NewTimer(time.Duration(timeout) * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("GAME_GRACEFUL_STOP_TIMEOUT")
		case <-tick.C:
			running, err = m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
			if err != nil {
				return err
			}
			if strings.TrimSpace(running) != "true" {
				return nil
			}
		}
	}
}
