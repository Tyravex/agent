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
	"strconv"
	"strings"
	"time"
)

func (m *Manager) WorkspaceEnabled() bool {
	info, err := os.Lstat(m.workspaceBinary)
	return err == nil && info.Mode().IsRegular()
}
func (m *Manager) ConfigureWorkspaceRunner(run CommandRunner) { m.workspaceRun = run }
func (m *Manager) workspaceHelper(ctx context.Context, payload protocol.ServiceInstallPayloadV2, requestID string, request workspacefs.Request) (protocol.WorkspaceResult, error) {
	var result protocol.WorkspaceResult
	if !m.WorkspaceEnabled() {
		return result, errors.New("WORKSPACE_HELPER_UNAVAILABLE")
	}
	directory, err := os.MkdirTemp("", "tyravex-workspace-")
	if err != nil {
		return result, err
	}
	defer func() { _ = os.Remove(filepath.Join(directory, "request.json")); _ = os.Remove(directory) }()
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
	if request.Operation == "minecraft.install" {
		network, image = "bridge", payload.Runtime.Image
	}
	args = append(args, "--label", "dev.tyravex.job="+requestID, "--network", network, "--user", "0:0", "--cap-add", "CHOWN", "--cap-add", "DAC_OVERRIDE", "--mount", "type=volume,source="+volumeName(payload.ServiceID)+",target=/data", "--mount", "type=bind,source="+directory+",target=/request,readonly", "--mount", "type=bind,source="+m.workspaceBinary+",target=/tyravex-helper,readonly")
	if strings.HasPrefix(request.Operation, "backup.") {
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
	output, err := m.workspaceRun(ctx, args...)
	if err != nil {
		return result, errors.New("WORKSPACE_HELPER_FAILED")
	}
	if json.Unmarshal([]byte(output), &result) != nil {
		return result, errors.New("WORKSPACE_RESULT_INVALID")
	}
	return result, nil
}
func workspaceRead(operation string) bool {
	switch operation {
	case "files.list", "files.read", "files.readChunk", "files.tree", "runtime.status", "backup.list", "backup.read":
		return true
	}
	return false
}
func (m *Manager) Workspace(ctx context.Context, request protocol.WorkspaceRequest) (protocol.WorkspaceResult, error) {
	var result protocol.WorkspaceResult
	if request.NodeID != m.nodeID || !safeServiceID.MatchString(request.ServiceID) || !protocol.ValidWorkspaceID(request.RequestID) {
		return result, errors.New("INVALID_WORKSPACE_BINDING")
	}
	m.mu.Lock()
	state, known := m.states[request.ServiceID]
	m.mu.Unlock()
	if !known || !state.Ready || state.Configuration == nil {
		return result, errors.New("SERVICE_NOT_INSTALLED")
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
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
	if err := m.ownedContainer(ctx, request.ServiceID); err != nil {
		return result, err
	}
	running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(request.ServiceID))
	if err != nil {
		return result, err
	}
	if (request.Operation == "backup.create" || request.Operation == "backup.restore") && strings.TrimSpace(running) == "true" {
		return result, errors.New("STOP_SERVICE_FOR_BACKUP")
	}
	helper := workspacefs.Request{Operation: request.Operation, Args: request.Args, MaxBytes: state.DiskMB * 1048576, ProjectDirectory: state.Configuration.Project.Subdirectory, StartupMode: state.Configuration.Catalog.Startup.Mode, PackageManager: state.Configuration.Catalog.Install.PackageManager}
	if helper.MaxBytes > 2*1024*1024*1024 {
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
		data := map[string]any{"running": strings.TrimSpace(running) == "true", "measuredAt": time.Now().UTC().Format(time.RFC3339), "diskBytes": state.UsedDiskBytes, "startBlockers": preflight.Data["startBlockers"]}
		if data["running"] == true {
			stats, e := m.command(ctx, "container", "stats", "--no-stream", "--format", "{{json .}}", containerName(request.ServiceID))
			if e == nil {
				var usage struct {
					CPU    string `json:"CPUPerc"`
					Memory string `json:"MemUsage"`
				}
				if json.Unmarshal([]byte(stats), &usage) == nil {
					if value, e := strconv.ParseFloat(strings.TrimSuffix(usage.CPU, "%"), 64); e == nil {
						data["cpuPercent"] = value
					}
					data["memoryBytes"] = parseMemoryBytes(strings.Split(usage.Memory, "/")[0])
				}
			}
		} else {
			data["cpuPercent"] = 0
			data["memoryBytes"] = 0
		}
		logs, e := m.workspaceRun(ctx, "container", "logs", "--tail", "200", "--timestamps", containerName(request.ServiceID))
		if e == nil {
			if len(logs) > 65536 {
				logs = logs[len(logs)-65536:]
			}
			data["logs"] = logs
		}
		return protocol.WorkspaceResult{OK: true, Data: data}, nil
	}
	if !workspaceRead(request.Operation) && (!strings.HasPrefix(request.Operation, "backup.") || request.Operation == "backup.restore") {
		_ = m.updateState(request.ServiceID, func(s *State) error { s.RuntimeEdited = true; s.Prepared = false; return nil })
	}
	result, err = m.workspaceHelper(ctx, *state.Configuration, request.RequestID, helper)
	if err == nil && result.OK && !workspaceRead(request.Operation) && !strings.HasPrefix(request.Operation, "backup.") || err == nil && result.OK && request.Operation == "backup.restore" {
		_ = m.updateState(request.ServiceID, func(s *State) error { s.RuntimeEdited = true; s.Prepared = false; return nil })
	}
	return result, err
}
func parseMemoryBytes(value string) any {
	value = strings.TrimSpace(value)
	units := []struct {
		suffix string
		factor float64
	}{{"GiB", 1073741824}, {"MiB", 1048576}, {"KiB", 1024}, {"GB", 1e9}, {"MB", 1e6}, {"kB", 1e3}, {"B", 1}}
	for _, unit := range units {
		if strings.HasSuffix(value, unit.suffix) {
			number, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(value, unit.suffix)), 64)
			if err == nil && number >= 0 {
				return int64(number * unit.factor)
			}
		}
	}
	return nil
}
func defaultWorkspaceBinary() string {
	binary, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(binary), "tyravex-workspace-linux-"+runtime.GOARCH)
}
