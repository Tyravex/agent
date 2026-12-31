package installation

import (
	"context"
	"errors"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"github.com/Tyravex/agent/internal/workspacefs"
	"strings"
	"time"
)

// A normal stop never escalates to SIGKILL when a game is still saving its data.
func (m *Manager) stopNativeSteamGame(ctx context.Context, id string, recipe steamgames.Recipe) error {
	if recipe.ID == "rust" {
		m.mu.Lock()
		state := m.states[id]
		m.mu.Unlock()
		if state.Configuration == nil {
			return errors.New("RUST_CONTROLS_UNAVAILABLE")
		}
		running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
		if err != nil {
			return err
		}
		if strings.TrimSpace(running) != "true" {
			return nil
		}
		result, err := m.workspaceHelper(ctx, *state.Configuration, id+"-rust-stop", workspacefs.Request{Operation: "rust.console", Args: workspacefs.Args{Command: "quit"}})
		if err != nil {
			return err
		}
		if !result.OK {
			return errors.New("RUST_CONTROLS_UNAVAILABLE")
		}
		if err := m.waitNativeGameStopped(ctx, id, recipe.StopTimeoutSeconds); err != nil {
			return err
		}
		return m.verifyRustShutdown(ctx, id)
	}
	if recipe.ID == "necesse" {
		running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
		if err != nil {
			return err
		}
		if strings.TrimSpace(running) != "true" {
			return nil
		}
		if err := m.stopNativeGame(ctx, id, recipe.StopSignal, recipe.StopCommand, recipe.StopTimeoutSeconds); err != nil {
			return err
		}
		return m.verifyNecesseShutdown(ctx, id)
	}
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
	return m.waitNativeGameStopped(ctx, id, timeout)
}

func (m *Manager) waitNativeGameStopped(ctx context.Context, id string, timeout int) error {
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
			running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
			if err != nil {
				return err
			}
			if strings.TrimSpace(running) != "true" {
				return nil
			}
		}
	}
}
