package installation

import (
	"context"
	"errors"
	"time"

	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
)

func (m *Manager) readRuntimeLogs(ctx context.Context, id string) (protocol.WorkspaceResult, error) {
	logs, err := m.workspaceCommand(ctx, "container", "logs", "--tail", "200", "--timestamps", containerName(id))
	if err != nil {
		return protocol.WorkspaceResult{}, errors.New("RUNTIME_LOGS_UNAVAILABLE")
	}
	if len(logs) > 65536 {
		logs = logs[len(logs)-65536:]
	}
	return protocol.WorkspaceResult{OK: true, Data: map[string]any{"logs": logs}}, nil
}

func (m *Manager) readRuntimePreflight(ctx context.Context, state State, id string, running bool) (protocol.WorkspaceResult, error) {
	// A running process has already passed start checks. Every real start revalidates independently.
	if running {
		return protocol.WorkspaceResult{OK: true, Data: map[string]any{"running": true, "startBlockers": []string{}, "checkedAt": time.Now().UTC().Format(time.RFC3339)}}, nil
	}
	request := workspacefs.Request{Operation: "runtime.preflight", ProjectDirectory: state.Configuration.Project.Subdirectory, StartupMode: state.Configuration.Catalog.Startup.Mode, PackageManager: state.Configuration.Catalog.Install.PackageManager}
	if state.Configuration.Catalog.Startup.Entrypoint != nil {
		request.Entrypoint = *state.Configuration.Catalog.Startup.Entrypoint
	}
	return m.workspaceHelper(ctx, *state.Configuration, id, request)
}
