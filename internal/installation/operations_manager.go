package installation

import (
	"context"
	"github.com/Tyravex/agent/internal/serviceops"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"strings"
)

// OperationsManager intercepts user commands, while internal cleanup retains the original Manager methods.
type OperationsManager struct {
	*Manager
	Controller *serviceops.Controller
	Sftp       bool
}

func (m *OperationsManager) OperationsEnabled() bool { return m.Controller != nil }
func (m *OperationsManager) SftpEnabled() bool       { return m.Sftp }
func (m *OperationsManager) intent(id, state string) error {
	if m.Controller == nil {
		return nil
	}
	return m.Controller.SetDesiredIfConfigured(id, state)
}
func (m *OperationsManager) Start(ctx context.Context, id string) error {
	if err := m.intent(id, "RUNNING"); err != nil {
		return err
	}
	return m.Manager.Start(ctx, id)
}
func (m *OperationsManager) Stop(ctx context.Context, id string) error {
	if err := m.intent(id, "STOPPED"); err != nil {
		return err
	}
	return m.Manager.Stop(ctx, id)
}
func (m *OperationsManager) Restart(ctx context.Context, id string) error {
	if err := m.intent(id, "RUNNING"); err != nil {
		return err
	}
	return m.Manager.Restart(ctx, id)
}
func (m *OperationsManager) Kill(ctx context.Context, id string) error {
	if err := m.intent(id, "STOPPED"); err != nil {
		return err
	}
	return m.Manager.Kill(ctx, id)
}
func (m *OperationsManager) StartConfigured(ctx context.Context, p protocol.ServiceInstallPayloadV2, v map[string]string, f *protocol.ProjectFilesBundle) error {
	if err := m.intent(p.ServiceID, "RUNNING"); err != nil {
		return err
	}
	return m.Manager.StartConfigured(ctx, p, v, f)
}
func (m *OperationsManager) Workspace(ctx context.Context, r protocol.WorkspaceRequest) (protocol.WorkspaceResult, error) {
	if r.Operation == "runtime.input" {
		command := strings.ToLower(strings.TrimSpace(r.Args.Command))
		if command == "stop" || command == "minecraft:stop" {
			m.Manager.mu.Lock()
			state, known := m.Manager.states[r.ServiceID]
			m.Manager.mu.Unlock()
			if known && state.Configuration != nil && state.Configuration.Project.Kind == "minecraft" {
				if err := m.intent(r.ServiceID, "STOPPED"); err != nil {
					return protocol.WorkspaceResult{}, err
				}
			}
		}
	}
	return m.Manager.Workspace(ctx, r)
}
