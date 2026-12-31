package installation

import (
	"context"
	"errors"
	"github.com/Tyravex/agent/internal/games/nativearchive"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"strings"
	"unicode"

	"github.com/Tyravex/agent/internal/games/sevendaystodie"
	mctools "github.com/Tyravex/agent/internal/minecraft/tools"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
)

func (m *Manager) ConfigureConsoleInput(input func(context.Context, string, string) error) {
	m.consoleInput = input
}

func (m *Manager) runtimeConsole(ctx context.Context, state State, request protocol.WorkspaceRequest, running bool) (protocol.WorkspaceResult, error) {
	rust := state.Configuration.Egg.Key == "tyravex.rust.vanilla"
	minecraft := state.Configuration.Project.Kind == "minecraft"
	supported, transport, reason := minecraft, "rcon", "RCON_INPUT"
	if request.Operation == "runtime.console" && minecraft {
		// Inspect only the private control readiness; do not return credentials or run commands.
		result, err := m.workspaceHelper(ctx, *state.Configuration, request.RequestID, workspacefs.Request{
			Operation: "minecraft.console.read", ProjectDirectory: state.Configuration.Project.Subdirectory,
		})
		if err != nil {
			return protocol.WorkspaceResult{}, err
		}
		if !result.OK {
			return result, nil
		}
		var valid bool
		supported, valid = result.Data["controlsEnabled"].(bool)
		if !valid {
			return protocol.WorkspaceResult{}, errors.New("MC_CONTROLS_UNAVAILABLE")
		}
		if !supported {
			reason = "CONTROLS_REQUIRED"
		}
	}
	sevenDays := state.Configuration.Project.Kind == "steam" && state.Configuration.Project.AppID == 294420
	if sevenDays {
		supported, transport, reason = true, "telnet", "APPLICATION_INPUT"
	}
	if !minecraft && !sevenDays {
		transport, reason = "stdin", "APPLICATION_INPUT"
		value, err := m.command(ctx, "container", "inspect", "--format", "{{.Config.OpenStdin}}", containerName(request.ServiceID))
		if err != nil {
			return protocol.WorkspaceResult{}, errors.New("CONSOLE_UNAVAILABLE")
		}
		supported = strings.TrimSpace(value) == "true" && m.consoleInput != nil
		if !supported {
			reason = "STDIN_NOT_ENABLED"
		}
	}
	if recipe, known := steamgames.Lookup(state.Configuration.Egg.Key); known && !recipe.ConsoleInput {
		supported = false
		reason = "STDIN_NOT_ENABLED"
	}
	if recipe, known := nativearchive.Lookup(state.Configuration.Egg.Key); known && !recipe.ConsoleInput {
		supported = false
		reason = "STDIN_NOT_ENABLED"
	}
	if rust {
		supported, transport, reason = m.WorkspaceEnabled(), "webrcon", "APPLICATION_INPUT"
	}
	if request.Operation == "runtime.console" {
		if supported && !running {
			reason = "STOPPED"
		}
		return protocol.WorkspaceResult{OK: true, Data: map[string]any{"supported": supported, "running": running, "transport": transport, "reason": reason}}, nil
	}
	input := request.Args.Command
	if len(input) == 0 || len(input) > 1024 || strings.TrimSpace(input) == "" {
		return protocol.WorkspaceResult{}, errors.New("CONSOLE_INVALID_COMMAND")
	}
	for _, r := range input {
		if unicode.IsControl(r) {
			return protocol.WorkspaceResult{}, errors.New("CONSOLE_INVALID_COMMAND")
		}
	}
	if !running {
		return protocol.WorkspaceResult{}, errors.New("CONSOLE_SERVICE_STOPPED")
	}
	if !supported {
		return protocol.WorkspaceResult{}, errors.New("CONSOLE_STDIN_NOT_ENABLED")
	}
	if rust {
		return m.workspaceHelper(ctx, *state.Configuration, request.RequestID, workspacefs.Request{Operation: "rust.console", Args: workspacefs.Args{Command: input}})
	}
	if sevenDays {
		response, err := m.command(ctx, "exec", containerName(request.ServiceID), "python3", "-c", sevendaystodie.ConsoleScript, input)
		if err != nil {
			return protocol.WorkspaceResult{}, errors.New("CONSOLE_UNAVAILABLE")
		}
		return protocol.WorkspaceResult{OK: true, Data: map[string]any{"commandAccepted": true, "response": response}}, nil
	}
	if minecraft {
		return m.workspaceHelper(ctx, *state.Configuration, request.RequestID, workspacefs.Request{Operation: "minecraft.console.write", MinecraftLive: true, Args: workspacefs.Args{Tool: &mctools.Input{Command: input}}, ProjectDirectory: state.Configuration.Project.Subdirectory})
	}
	if err := m.consoleInput(ctx, containerName(request.ServiceID), input); err != nil {
		return protocol.WorkspaceResult{}, err
	}
	return protocol.WorkspaceResult{OK: true, Data: map[string]any{"commandAccepted": true}}, nil
}
