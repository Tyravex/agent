package app

import (
	"context"
	"net/url"

	commands "github.com/Tyravex/agent/internal/command"
	"github.com/Tyravex/agent/internal/installation"
	"github.com/Tyravex/agent/internal/runtime/docker"
	transport "github.com/Tyravex/agent/internal/transport/panelws"
)

// prepareServices binds storage monitoring and all commands to the same ownership manager.
// Initialization creates local state only; Docker commands start after Runner.Run.
func (r *Runner) prepareServices() (*installation.Manager, error) {
	parsed, err := url.Parse(r.config.PanelURL)
	if err != nil || parsed.Scheme != "https" || !r.config.DockerEnabled || r.ownership != nil {
		return nil, ErrRunnerOwnershipExecutionUnavailable
	}
	client, err := transport.NewClientWithCAFile(r.config)
	if err != nil {
		return nil, err
	}
	host, err := docker.LocalEngineHost(r.config.DockerHost)
	if err != nil {
		return nil, err
	}
	runtime, err := docker.NewRuntimeWithHost(host)
	if err != nil {
		return nil, err
	}
	manager, err := installation.NewManager(r.config.NodeID, r.config.NodeToken, r.config.ServiceStateDirectory, runtime.RunManagedCommand)
	if err != nil {
		return nil, err
	}
	manager.ConfigureWorkspaceRunner(runtime.RunWorkspaceCommand)
	manager.ConfigureBackups(r.config.BackupProvider, r.config.BackupResticBinary)
	manager.ConfigureConsoleInput(runtime.RunServiceInput)
	managed, err := r.prepareAdditionalServices(manager, client.OperationsHTTPClient())
	if err != nil {
		return nil, err
	}
	execution, err := transport.NewOwnershipExecution(r.config.NodeID, commands.NewOwnershipSyncManager(r.config.NodeID), managed)
	if err != nil {
		return nil, err
	}
	if err = execution.EnableInstallation(managed); err != nil {
		return nil, err
	}
	r.transport = client
	r.ownership = execution
	r.ownershipConnections = execution.ConnectionManager()
	return manager, nil
}
func (r *Runner) connectServices(ctx context.Context) (*transport.Session, error) {
	if r.ownership != nil && r.config.ServicesEnabled {
		return r.transport.ConnectWithOwnershipExecution(ctx, r.ownership)
	}
	return r.transport.ConnectWithOwnership(ctx, r.ownershipConnections)
}
