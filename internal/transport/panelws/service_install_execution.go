package panelws

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	commands "github.com/Tyravex/agent/internal/command"
	"github.com/Tyravex/agent/internal/transport/protocol"
)

type InstallationExecutor interface {
	Install(context.Context, protocol.ServiceInstallPayloadV2, map[string]string) error
}
type ConfiguredStartExecutor interface {
	StartConfigured(context.Context, protocol.ServiceInstallPayloadV2, map[string]string, *protocol.ProjectFilesBundle) error
}

func (e *ownedInstallationExecutor) StartConfigured(ctx context.Context, payload protocol.ServiceInstallPayloadV2, values map[string]string, files *protocol.ProjectFilesBundle) error {
	executor, ok := e.installer.(ConfiguredStartExecutor)
	if !ok {
		return ErrCommandExecutorUnavailable
	}
	return e.withInstallation(ctx, payload, func(ctx context.Context) error { return executor.StartConfigured(ctx, payload, values, files) })
}

type FileInstallationExecutor interface {
	InstallFiles(context.Context, protocol.ServiceInstallPayloadV2, map[string]string, *protocol.ProjectFilesBundle) error
}
type projectFilesProvider func(context.Context, protocol.EnvironmentBinding, protocol.ServiceGitProject) (*protocol.ProjectFilesBundle, error)
type environmentProvider func(context.Context, protocol.EnvironmentBinding, map[string]bool) (map[string]string, error)
type ownedInstallationExecutor struct {
	CommandExecutor
	installer   InstallationExecutor
	syncManager *commands.OwnershipSyncManager
	nodeID      string
	generation  uint64
}

func (e *ownedInstallationExecutor) Install(ctx context.Context, payload protocol.ServiceInstallPayloadV2, values map[string]string) error {
	return e.withInstallation(ctx, payload, func(ctx context.Context) error { return e.installer.Install(ctx, payload, values) })
}
func (e *ownedInstallationExecutor) InstallFiles(ctx context.Context, payload protocol.ServiceInstallPayloadV2, values map[string]string, files *protocol.ProjectFilesBundle) error {
	installer, ok := e.installer.(FileInstallationExecutor)
	if !ok {
		return ErrCommandExecutorUnavailable
	}
	return e.withInstallation(ctx, payload, func(ctx context.Context) error { return installer.InstallFiles(ctx, payload, values, files) })
}
func (e *ownedInstallationExecutor) withInstallation(ctx context.Context, payload protocol.ServiceInstallPayloadV2, run func(context.Context) error) error {
	if e.installer == nil || payload.NodeID != e.nodeID {
		return ErrCommandExecutorUnavailable
	}
	return e.syncManager.WithAuthorizedServiceForGeneration(ctx, e.generation, e.nodeID, payload.ServiceID, func() error {
		installCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		done := make(chan struct{})
		defer func() { cancel(); <-done }()
		go func() {
			defer close(done)
			ticker := time.NewTicker(250 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-installCtx.Done():
					return
				case <-ticker.C:
					if err := e.syncManager.WithAuthorizedServiceForGeneration(installCtx, e.generation, e.nodeID, payload.ServiceID, func() error { return nil }); err != nil {
						cancel()
						return
					}
				}
			}
		}()
		return run(installCtx)
	})
}
func (b *ownershipExecutorBinder) FileInstallationEnabled() bool {
	if b == nil {
		return false
	}
	_, ok := b.installer.(FileInstallationExecutor)
	return ok
}
func (b *ownershipExecutorBinder) InstallationEnabled() bool { return b != nil && b.installer != nil }
func (e *OwnershipExecution) EnableInstallation(installer InstallationExecutor) error {
	if e == nil || e.binder == nil || installer == nil || e.binder.installer != nil {
		return ErrOwnershipExecutionUnavailable
	}
	e.binder.installer = installer
	return nil
}
func (e *OwnershipExecution) ConnectionManager() *commands.OwnershipConnectionManager {
	return e.connections
}

func (s *Session) handleInstallationV2(ctx context.Context, data json.RawMessage) error {
	var identity struct {
		Operation string `json:"operation"`
	}
	if err := json.Unmarshal(data, &identity); err != nil {
		return err
	}
	starting := identity.Operation == "service.start" || identity.Operation == "service.restart"
	command, err := protocol.DecodeServiceInstallCommandV2(data)
	if starting {
		command, err = protocol.DecodeServiceStartCommandV2(data)
	}
	if err != nil {
		return err
	}
	if command.Parameters.NodeID != s.welcome.NodeID {
		return errors.New("installation targets another node")
	}
	if s.installer == nil || s.environmentProvider == nil || s.ownership == nil {
		return ErrCommandExecutorUnavailable
	}
	s.commandState.mu.Lock()
	if _, exists := s.commandState.seen[command.CommandID]; exists {
		s.commandState.mu.Unlock()
		return ErrDuplicateCommandID
	}
	if len(s.commandState.seen) >= maxRememberedCommands {
		s.commandState.mu.Unlock()
		return ErrCommandHistoryFull
	}
	if s.commandState.registry != nil {
		if err := s.commandState.registry.reserve(command.CommandID); err != nil {
			s.commandState.mu.Unlock()
			return err
		}
	}
	s.commandState.seen[command.CommandID] = struct{}{}
	busy := s.commandState.active
	var done chan struct{}
	if !busy {
		done = make(chan struct{})
		s.commandState.active = true
		s.commandState.done = done
	}
	s.commandState.mu.Unlock()
	if err := s.sendEnvelope(ctx, "command.accepted", protocol.CommandAccepted{CommandID: command.CommandID}); err != nil {
		if !busy {
			s.finishCommand(done)
		}
		return err
	}
	if busy {
		result, _ := protocol.NewFailedCommandResult(command.CommandID, "COMMAND_BUSY", "Another service operation is in progress")
		return s.sendEnvelope(ctx, "command.result", result)
	}
	go func() {
		defer s.finishCommand(done)
		installationTimeout := 15 * time.Minute
		if command.Parameters.Project.Kind == "steam" && command.Parameters.Project.AppID == 294420 || command.Parameters.Project.Kind == "hytale" {
			installationTimeout = 35 * time.Minute
		}
		installCtx, cancel := context.WithTimeout(ctx, installationTimeout)
		defer cancel()
		allowed := make(map[string]bool)
		for _, variable := range command.Parameters.Variables {
			allowed[variable.Key] = variable.Required
		}
		values, err := s.environmentProvider(installCtx, protocol.EnvironmentBinding{NodeID: s.welcome.NodeID, ServiceID: command.ServiceID, JobID: command.Parameters.JobID, CommandID: command.CommandID, SessionID: s.welcome.SessionID}, allowed)
		if err == nil {
			if command.Parameters.Project.Kind == "files" {
				installer, ok := s.installer.(FileInstallationExecutor)
				if !ok || s.projectFilesProvider == nil {
					err = ErrCommandExecutorUnavailable
				} else {
					var files *protocol.ProjectFilesBundle
					files, err = s.projectFilesProvider(installCtx, protocol.EnvironmentBinding{NodeID: s.welcome.NodeID, ServiceID: command.ServiceID, JobID: command.Parameters.JobID, CommandID: command.CommandID, SessionID: s.welcome.SessionID}, command.Parameters.Project)
					if err == nil {
						if starting {
							executor, ok := s.installer.(ConfiguredStartExecutor)
							if !ok {
								err = ErrCommandExecutorUnavailable
							} else {
								err = executor.StartConfigured(installCtx, command.Parameters, values, files)
							}
						} else {
							err = installer.InstallFiles(installCtx, command.Parameters, values, files)
						}
					}
				}
			} else {
				if starting {
					executor, ok := s.installer.(ConfiguredStartExecutor)
					if !ok {
						err = ErrCommandExecutorUnavailable
					} else {
						err = executor.StartConfigured(installCtx, command.Parameters, values, nil)
					}
				} else {
					err = s.installer.Install(installCtx, command.Parameters, values)
				}
			}
		}
		for key := range values {
			delete(values, key)
		}
		var result protocol.CommandResult
		if err != nil {
			code := protocol.InstallationFailureCode(err)
			if starting {
				code = "SERVICE_START_FAILED"
			}
			result, _ = protocol.NewFailedCommandResult(command.CommandID, code, "Service operation failed; existing data was preserved")
		} else {
			result, _ = protocol.NewSuccessfulCommandResult(command.CommandID)
		}
		if ctx.Err() != nil {
			return
		}
		if err := s.sendEnvelope(ctx, "command.result", result); err != nil {
			s.shutdown(errors.New("installation result delivery failed"))
		}
	}()
	return nil
}
