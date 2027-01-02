package installation

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func (m *Manager) WorkspaceEnabled() bool {
	info, err := os.Lstat(m.workspaceBinary)
	return err == nil && info.Mode().IsRegular()
}
func (m *Manager) ConfigureWorkspaceRunner(run CommandRunner) { m.workspaceRun = run }

// The mounted binary is operator configuration, never a path from the panel client.
func (m *Manager) ConfigureBackups(provider, binary string) {
	m.backupProvider, m.backupResticBinary = provider, binary
}
func (m *Manager) workspaceHelper(ctx context.Context, payload protocol.ServiceInstallPayloadV2, requestID string, request workspacefs.Request) (protocol.WorkspaceResult, error) {
	var result protocol.WorkspaceResult
	// Derive this policy only from agent-owned installation state, never file arguments.
	request.ManagedMinecraft = payload.Project.Kind == "minecraft"
	request.ManagedProxy = payload.Project.Kind == "minecraft-proxy"
	if !m.WorkspaceEnabled() {
		return result, errors.New("WORKSPACE_HELPER_UNAVAILABLE")
	}
	directory, err := os.MkdirTemp("", "tyravex-workspace-")
	if err != nil {
		return result, err
	}
	defer func() { _ = os.Remove(filepath.Join(directory, "request.json")); _ = os.Remove(directory) }()
	if strings.HasPrefix(request.Operation, "backup.") || request.Operation == "rust.wipe" {
		request.BackupDefaultProvider = m.backupProvider
		if m.backupResticBinary != "" {
			request.ResticBinary = "/tyravex-restic"
		}
	}
	body, err := json.Marshal(request)
	if err != nil {
		return result, err
	}
	if err = os.WriteFile(filepath.Join(directory, "request.json"), body, 0600); err != nil {
		return result, err
	}
	name := "tyravex-workspace-" + requestID
	args := append([]string{"container", "run", "--rm", "--name", name}, m.common(payload.ServiceID, payload.Resources)...)
	network, image := "none", m.scannerImage
	// Download helpers need the Java runtime's system CA bundle. The minimal scanner
	// has no trust store; local JAR management keeps network access disabled.
	if request.Operation == "minecraft.extensions.apply" && request.Args.Tool != nil && request.Args.Tool.ExtensionPlan != nil {
		for _, artifact := range request.Args.Tool.ExtensionPlan.Files {
			if artifact.URL != "" {
				network, image = "bridge", payload.Runtime.Image
				break
			}
		}
	}
	if request.Operation == "proxy.install" || request.Operation == "minecraft.install" || request.Operation == "software.stage" {
		network, image = "bridge", payload.Runtime.Image
		if request.SoftwareArtifact != nil {
			installerPayload := payload
			installerPayload.Project.SoftwareArtifact = request.SoftwareArtifact
			var err error
			image, err = m.minecraftInstallerImage(ctx, installerPayload)
			if err != nil {
				return result, err
			}
			if request.SoftwareArtifact.Engine == "spigot" || request.SoftwareArtifact.Engine == "forge" || request.SoftwareArtifact.Engine == "neoforge" || request.SoftwareArtifact.Engine == "quilt" || request.SoftwareArtifact.Engine == "arclight" || request.SoftwareArtifact.Engine == "spongeforge" {
				args = append(args, "--cap-add", "SETUID", "--cap-add", "SETGID", "--cap-add", "FOWNER")
			}
		}
	}
	if request.Operation == "rust.console" && payload.Egg.Key == "tyravex.rust.vanilla" {
		network = "container:" + containerName(payload.ServiceID)
	}
	if strings.HasPrefix(request.Operation, "minecraft.") && request.Operation != "minecraft.install" && request.MinecraftLive {
		network = "container:" + containerName(payload.ServiceID)
	}
	args = append(args, "--label", "dev.tyravex.job="+requestID, "--network", network, "--user", "0:0", "--cap-add", "CHOWN", "--cap-add", "DAC_OVERRIDE", "--mount", "type=volume,source="+volumeName(payload.ServiceID)+",target=/data,volume-nocopy", "--mount", "type=bind,source="+directory+",target=/request,readonly", "--mount", "type=bind,source="+m.workspaceBinary+",target=/tyravex-helper,readonly")
	if strings.HasPrefix(request.Operation, "backup.") || request.Operation == "rust.wipe" {
		if m.backupResticBinary != "" {
			args = append(args, "--mount", "type=bind,source="+m.backupResticBinary+",target=/tyravex-restic,readonly")
		}
		backupVolume := "tyravex-backups-" + payload.ServiceID
		labels, err := m.command(ctx, "volume", "inspect", "--format", "{{json .Labels}}", backupVolume)
		if err != nil {
			create := append([]string{"volume", "create"}, m.labels(payload.ServiceID)...)
			create = append(create, backupVolume)
			if _, err = m.command(ctx, create...); err != nil {
				return result, err
			}
		}
		labels, err = m.command(ctx, "volume", "inspect", "--format", "{{json .Labels}}", backupVolume)
		if err != nil {
			return result, errors.New("BACKUP_OWNERSHIP_UNAVAILABLE")
		}
		{
			var values map[string]string
			if json.Unmarshal([]byte(labels), &values) != nil || values["dev.tyravex.node"] != m.nodeID || values["dev.tyravex.service"] != payload.ServiceID {
				return result, errors.New("BACKUP_OWNERSHIP_MISMATCH")
			}
		}
		args = append(args, "--mount", "type=volume,source="+backupVolume+",target=/backups")
	}
	if request.Transfer != nil {
		args = append(args, "--mount", "type=volume,source=tyravex-transfer-"+request.Transfer.ID+",target=/transfer")
		args = append(args, "--mount", "type=volume,source=tyravex-backups-"+payload.ServiceID+",target=/backups")
	}
	args = append(args, "--entrypoint", "/tyravex-helper", image)
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		labels, err := m.command(cleanup, "container", "inspect", "--format", "{{json .Config.Labels}}", name)
		var values map[string]string
		if err == nil && json.Unmarshal([]byte(labels), &values) == nil && values["dev.tyravex.node"] == m.nodeID && values["dev.tyravex.service"] == payload.ServiceID && values["dev.tyravex.job"] == requestID {
			_, _ = m.command(cleanup, "container", "rm", "--force", name)
		}
	}()
	output, err := m.workspaceCommand(ctx, args...)
	if err != nil {
		return result, errors.New("WORKSPACE_HELPER_FAILED")
	}
	if json.Unmarshal([]byte(output), &result) != nil {
		return result, errors.New("WORKSPACE_RESULT_INVALID")
	}
	return result, nil
}
func workspaceRead(operation string) bool {
	if strings.HasPrefix(operation, "minecraft.") && strings.HasSuffix(operation, ".read") {
		return true
	}
	switch operation {
	case "files.list", "files.read", "files.readChunk", "files.tree", "runtime.status", "runtime.metrics", "runtime.logs", "runtime.preflight", "runtime.network", "runtime.console", "software.detect", "backup.list", "backup.read":
		return true
	}
	return false
}
func (m *Manager) Workspace(ctx context.Context, request protocol.WorkspaceRequest) (result protocol.WorkspaceResult, err error) {
	started := time.Now()
	timing := &workspaceTiming{}
	ctx = context.WithValue(ctx, workspaceTimingKey{}, timing)
	defer func() {
		if result.OK && result.Data != nil {
			result.Data["diagnostics"] = map[string]any{"dockerMs": float64(timing.dockerNanos.Load()) / 1e6, "agentExecutionMs": float64(time.Since(started)) / 1e6}
		}
	}()
	if request.NodeID != m.nodeID || !safeServiceID.MatchString(request.ServiceID) || !protocol.ValidWorkspaceID(request.RequestID) {
		return result, errors.New("INVALID_WORKSPACE_BINDING")
	}
	m.mu.Lock()
	state, known := m.states[request.ServiceID]
	backupRead := strings.HasPrefix(request.Operation, "backup.") && workspaceRead(request.Operation)
	if backupRead {
		if state.TransferID != "" {
			m.mu.Unlock()
			return result, errors.New("SERVICE_TRANSFER_ACTIVE")
		}
		if _, busy := m.active[request.ServiceID]; busy {
			m.mu.Unlock()
			return result, errors.New("SERVICE_OPERATION_ACTIVE")
		}
		if m.transferReaders == nil {
			m.transferReaders = make(map[string]int)
		}
		m.transferReaders[request.ServiceID]++
	}
	m.mu.Unlock()
	if backupRead {
		defer func() { m.mu.Lock(); m.transferReaders[request.ServiceID]--; m.mu.Unlock() }()
	}
	if !known || (!state.Ready && !strings.HasPrefix(request.Operation, "software.")) || state.Configuration == nil {
		return result, errors.New("SERVICE_NOT_INSTALLED")
	}
	if state.TransferID != "" && !strings.HasPrefix(request.Operation, "runtime.") {
		return result, errors.New("SERVICE_TRANSFER_ACTIVE")
	}
	if state.TransferID != "" && (request.Operation == "runtime.input" || request.Operation == "runtime.console") {
		return result, errors.New("SERVICE_TRANSFER_ACTIVE")
	}
	timeout := 120 * time.Second
	if request.Operation == "software.apply" || request.Operation == "rust.wipe" || strings.HasPrefix(request.Operation, "backup.") {
		timeout = 900 * time.Second
	}
	if strings.HasPrefix(request.Operation, "runtime.") {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if request.Operation == "backup.restore" || strings.HasPrefix(request.Operation, "files.") && !workspaceRead(request.Operation) {
		m.invalidateMinecraftPublicStatus(request.ServiceID)
		defer m.invalidateMinecraftPublicStatus(request.ServiceID)
	}
	if !workspaceRead(request.Operation) {
		m.mu.Lock()
		if _, busy := m.active[request.ServiceID]; busy {
			m.mu.Unlock()
			return result, errors.New("SERVICE_OPERATION_ACTIVE")
		}
		m.active[request.ServiceID] = cancel
		m.mu.Unlock()
		defer func() { m.mu.Lock(); delete(m.active, request.ServiceID); m.mu.Unlock() }()
	}
	if request.Operation == "software.apply" {
		return m.applySoftware(ctx, state, request)
	}
	if request.Operation == "software.detect" {
		return m.detectSoftware(ctx, state, request.RequestID, request.Args.Force)
	}
	if state.SoftwarePending != "" && !workspaceRead(request.Operation) {
		return result, errors.New("SOFTWARE_RECOVERY_REQUIRED")
	}
	if state.MinecraftPending != "" && !workspaceRead(request.Operation) && request.Operation != "minecraft.recovery.acknowledge" {
		return result, errors.New("MC_RECOVERY_REQUIRED")
	}
	if err := m.ownedContainer(ctx, request.ServiceID); err != nil {
		return result, err
	}
	running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(request.ServiceID))
	if err != nil {
		return result, err
	}
	if strings.HasPrefix(request.Operation, "minecraft.") {
		return m.minecraftTools(ctx, state, request, strings.TrimSpace(running) == "true")
	}
	if (request.Operation == "backup.create" || request.Operation == "backup.restore") && strings.TrimSpace(running) == "true" {
		return result, errors.New("STOP_SERVICE_FOR_BACKUP")
	}
	if request.Operation == "rust.wipe" {
		if state.Configuration.Egg.Key != "tyravex.rust.vanilla" || state.Configuration.Catalog.ProfileID == nil || *state.Configuration.Catalog.ProfileID != "auto-wipe" {
			return result, errors.New("RUST_WIPE_PROFILE_REQUIRED")
		}
		if strings.TrimSpace(running) != "false" {
			return result, errors.New("STOP_SERVICE_FOR_BACKUP")
		}
		if !request.Args.Force || (request.Args.Path != "map" && request.Args.Path != "map-and-blueprints") {
			return result, errors.New("RUST_WIPE_SCOPE_INVALID")
		}
	}
	if request.Operation == "runtime.console" || request.Operation == "runtime.input" {
		return m.runtimeConsole(ctx, state, request, strings.TrimSpace(running) == "true")
	}
	if request.Operation == "runtime.metrics" {
		return protocol.WorkspaceResult{OK: true, Data: m.runtimeMetrics(ctx, state, strings.TrimSpace(running) == "true")}, nil
	}
	if request.Operation == "runtime.logs" {
		return m.readRuntimeLogs(ctx, request.ServiceID)
	}
	if request.Operation == "runtime.preflight" {
		return m.readRuntimePreflight(ctx, state, request.RequestID, strings.TrimSpace(running) == "true")
	}
	if request.Operation == "runtime.network" {
		ports, verified := m.publishedPorts(ctx, request.ServiceID)
		return protocol.WorkspaceResult{OK: true, Data: map[string]any{"publishedPorts": ports, "portsVerified": verified, "measuredAt": time.Now().UTC().Format(time.RFC3339)}}, nil
	}
	helper := workspacefs.Request{Operation: request.Operation, Args: request.Args, MaxBytes: state.DiskMB * 1048576, ProjectDirectory: state.Configuration.Project.Subdirectory, StartupMode: state.Configuration.Catalog.Startup.Mode, PackageManager: state.Configuration.Catalog.Install.PackageManager}
	if request.Operation != "rust.wipe" && helper.MaxBytes > 2*1024*1024*1024 {
		helper.MaxBytes = 2 * 1024 * 1024 * 1024
	}
	if state.Configuration.Catalog.Startup.Entrypoint != nil {
		helper.Entrypoint = *state.Configuration.Catalog.Startup.Entrypoint
	}
	if request.Operation == "runtime.status" {
		helper.Operation = "runtime.preflight"
		preflight, err := m.workspaceHelper(ctx, *state.Configuration, request.RequestID, helper)
		if err != nil {
			return result, err
		}
		if !preflight.OK {
			return preflight, nil
		}
		data := m.runtimeMetrics(ctx, state, strings.TrimSpace(running) == "true")
		data["startBlockers"] = preflight.Data["startBlockers"]
		logs, e := m.workspaceCommand(ctx, "container", "logs", "--tail", "200", "--timestamps", containerName(request.ServiceID))
		if e == nil {
			if len(logs) > 65536 {
				logs = logs[len(logs)-65536:]
			}
			data["logs"] = logs
		}
		return protocol.WorkspaceResult{OK: true, Data: data}, nil
	}
	if !workspaceRead(request.Operation) && (!strings.HasPrefix(request.Operation, "backup.") || request.Operation == "backup.restore") {
		m.invalidateMetricSample(request.ServiceID)
		_ = m.updateState(request.ServiceID, func(s *State) error {
			s.RuntimeEdited = true
			s.Prepared = false
			s.SoftwareSourceRevision++
			return nil
		})
	}
	result, err = m.workspaceHelper(ctx, *state.Configuration, request.RequestID, helper)
	if err == nil && result.OK && !workspaceRead(request.Operation) && !strings.HasPrefix(request.Operation, "backup.") || err == nil && result.OK && request.Operation == "backup.restore" {
		_ = m.updateState(request.ServiceID, func(s *State) error {
			s.RuntimeEdited = true
			s.Prepared = false
			s.SoftwareSourceRevision++
			return nil
		})
	}
	return result, err
}
func defaultWorkspaceBinary() string {
	binary, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(binary), "tyravex-workspace-linux-"+runtime.GOARCH)
}
