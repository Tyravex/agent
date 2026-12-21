package installation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Transfer executes only panel-journaled steps. Staged data never grants ordinary service ownership.
func (m *Manager) Transfer(ctx context.Context, request protocol.WorkspaceRequest) (protocol.WorkspaceResult, error) {
	input := request.Args.Transfer
	if input == nil || request.NodeID != m.nodeID || !safeServiceID.MatchString(request.ServiceID) || !protocol.ValidWorkspaceID(request.RequestID) || !protocol.ValidWorkspaceID(input.ID) || request.Operation != "transfer."+input.Action {
		return protocol.WorkspaceResult{}, errors.New("TRANSFER_INVALID_REQUEST")
	}
	ctx, cancel := context.WithTimeout(ctx, 900*time.Second)
	defer cancel()
	m.mu.Lock()
	if _, busy := m.active[request.ServiceID]; busy || (input.Action == "freeze" && m.transferReaders[request.ServiceID] > 0) {
		m.mu.Unlock()
		return protocol.WorkspaceResult{}, errors.New("TRANSFER_AGENT_BUSY")
	}
	m.active[request.ServiceID] = cancel
	state, known := m.states[request.ServiceID]
	m.mu.Unlock()
	defer func() { m.mu.Lock(); delete(m.active, request.ServiceID); m.mu.Unlock() }()
	readonly := input.Action == "probe" || input.Action == "inspect" || input.Action == "read" || input.Action == "receipt" || input.Action == "authorize"
	receipt := filepath.Join(m.store.directory, "transfer-"+request.RequestID+".receipt")
	body, _ := json.Marshal(request)
	digest := sha256.Sum256(body)
	hash := hex.EncodeToString(digest[:])
	type journal struct {
		TransferID string                    `json:"transferId"`
		Hash       string                    `json:"hash"`
		Result     *protocol.WorkspaceResult `json:"result,omitempty"`
	}
	if !readonly {
		if raw, err := os.ReadFile(receipt); err == nil {
			var recorded journal
			if json.Unmarshal(raw, &recorded) != nil || recorded.Hash != hash {
				return protocol.WorkspaceResult{}, errors.New("TRANSFER_COMMAND_CONFLICT")
			}
			if recorded.Result != nil {
				return *recorded.Result, nil
			}
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_OUTCOME_UNKNOWN")
		} else if !os.IsNotExist(err) {
			return protocol.WorkspaceResult{}, err
		}
		raw, _ := json.Marshal(journal{Hash: hash, TransferID: input.ID})
		file, err := os.OpenFile(receipt, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return protocol.WorkspaceResult{}, err
		}
		_, err = file.Write(raw)
		if err == nil {
			err = file.Sync()
		}
		closeErr := file.Close()
		if err != nil {
			return protocol.WorkspaceResult{}, err
		}
		if closeErr != nil {
			return protocol.WorkspaceResult{}, closeErr
		}
	}
	result, err := m.transferStep(ctx, request, state, known)
	if err != nil {
		result = protocol.WorkspaceResult{OK: false, Error: workspacefs.ErrorCode(err)}
	}
	if !readonly {
		raw, _ := json.Marshal(journal{Hash: hash, TransferID: input.ID, Result: &result})
		temporary, writeErr := os.CreateTemp(m.store.directory, ".transfer-receipt-")
		if writeErr != nil {
			return protocol.WorkspaceResult{}, writeErr
		}
		name := temporary.Name()
		defer os.Remove(name)
		_ = temporary.Chmod(0600)
		_, writeErr = temporary.Write(raw)
		if writeErr == nil {
			writeErr = temporary.Sync()
		}
		closeErr := temporary.Close()
		if writeErr != nil {
			return protocol.WorkspaceResult{}, writeErr
		}
		if closeErr != nil {
			return protocol.WorkspaceResult{}, closeErr
		}
		if writeErr = os.Rename(name, receipt); writeErr != nil {
			return protocol.WorkspaceResult{}, writeErr
		}
	}
	return result, nil
}

func (m *Manager) transferStep(ctx context.Context, request protocol.WorkspaceRequest, state State, known bool) (protocol.WorkspaceResult, error) {
	input := request.Args.Transfer
	id := request.ServiceID
	if input.Action == "receipt" {
		if !protocol.ValidWorkspaceID(input.CommandID) {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_INVALID_REQUEST")
		}
		raw, err := os.ReadFile(filepath.Join(m.store.directory, "transfer-"+input.CommandID+".receipt"))
		if os.IsNotExist(err) {
			return protocol.WorkspaceResult{OK: true, Data: map[string]any{"found": false}}, nil
		}
		if err != nil {
			return protocol.WorkspaceResult{}, err
		}
		var receipt struct {
			TransferID string                    `json:"transferId"`
			Result     *protocol.WorkspaceResult `json:"result"`
		}
		if json.Unmarshal(raw, &receipt) != nil || receipt.TransferID != input.ID {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_BINDING_INVALID")
		}
		if receipt.Result == nil {
			return protocol.WorkspaceResult{OK: true, Data: map[string]any{"found": true, "result": protocol.WorkspaceResult{OK: false, Error: "TRANSFER_OUTCOME_UNKNOWN"}}}, nil
		}
		return protocol.WorkspaceResult{OK: true, Data: map[string]any{"found": true, "result": receipt.Result}}, nil
	}
	success := func(data map[string]any) (protocol.WorkspaceResult, error) {
		return protocol.WorkspaceResult{OK: true, Data: data}, nil
	}
	if input.Action == "authorize" {
		if !known || !state.Ready || (!(state.TransferID == input.ID && state.TransferRole == "incoming") && !(state.TransferID == "" && state.TransferLast == input.ID)) {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_BINDING_INVALID")
		}
		if err := m.ownedContainer(ctx, id); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
		if err != nil || strings.TrimSpace(running) != "false" {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_TARGET_NOT_STOPPED")
		}
		return success(map[string]any{"authorized": true, "activated": state.TransferID == ""})
	}
	if input.Action == "probe" || input.Action == "inspect" {
		info, err := m.command(ctx, "info", "--format", `{"engineId":{{json .ID}},"architecture":{{json .Architecture}},"os":{{json .OSType}},"memoryBytes":{{json .MemTotal}},"cpuCount":{{json .NCPU}}}`)
		var data map[string]any
		if err != nil || json.Unmarshal([]byte(info), &data) != nil {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_DOCKER_UNAVAILABLE")
		}
		data["stateExists"] = known
		data["resticAvailable"] = m.backupResticBinary != ""
		if input.Action == "inspect" {
			if !known || !state.Ready || !state.Prepared || state.Configuration == nil || state.SoftwarePending != "" || state.MinecraftPending != "" || state.TransferID != "" {
				return protocol.WorkspaceResult{}, errors.New("TRANSFER_SOURCE_UNAVAILABLE")
			}
			if err = m.ownedContainer(ctx, id); err != nil {
				return protocol.WorkspaceResult{}, err
			}
			data["state"] = state
		}
		return success(data)
	}
	if input.Action == "prepare" {
		if known {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_TARGET_EXISTS")
		}
		var incoming State
		if len(input.State) > 131072 || json.Unmarshal(input.State, &incoming) != nil || incoming.ServiceID != id || incoming.NodeID != m.nodeID || incoming.Configuration == nil || incoming.Configuration.NodeID != m.nodeID || incoming.Configuration.ServiceID != id || protocol.ValidateServiceInstallPayloadV2(*incoming.Configuration) != nil {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_STATE_INVALID")
		}
		for _, kind := range []string{"container", "volume"} {
			name := containerName(id)
			if kind == "volume" {
				name = volumeName(id)
			}
			found, err := m.command(ctx, "volume", "ls", "--filter", "name=^"+name+"$", "--format", "{{.Name}}")
			if kind == "container" {
				found, err = m.command(ctx, "container", "ls", "--all", "--filter", "name=^/"+name+"$", "--format", "{{.Names}}")
			}
			if err != nil || strings.TrimSpace(found) != "" {
				return protocol.WorkspaceResult{}, errors.New("TRANSFER_TARGET_EXISTS")
			}
		}
		backupFound, err := m.command(ctx, "volume", "ls", "--filter", "name=^tyravex-backups-"+id+"$", "--format", "{{.Name}}")
		if err != nil || strings.TrimSpace(backupFound) != "" {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_TARGET_EXISTS")
		}
		incoming.Ready = false
		incoming.TransferID = input.ID
		incoming.TransferRole = "incoming"
		incoming.TransferRestart = ""
		incoming.TransferRestored = 0
		incoming.TransferCopyBackups = input.CopyBackups
		incoming.TransferLast = ""
		incoming.SoftwarePending = ""
		incoming.MinecraftPending = ""
		fingerprint := sha256.Sum256([]byte(m.token + ":" + input.ID))
		incoming.Fingerprint = hex.EncodeToString(fingerprint[:])
		if err = m.setState(incoming); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		for _, volume := range []string{volumeName(id), "tyravex-backups-" + id} {
			if err = m.createTransferVolume(ctx, id, input.ID, volume); err != nil {
				return protocol.WorkspaceResult{}, err
			}
		}
		if _, err = m.command(ctx, "image", "pull", m.scannerImage); err != nil {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_IMAGE_UNAVAILABLE")
		}
		if _, err = m.command(ctx, "image", "pull", steamRuntimeImage(*incoming.Configuration)); err != nil {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_IMAGE_UNAVAILABLE")
		}
		return success(map[string]any{"prepared": true})
	}
	if input.Action == "abort" && !known {
		for _, kind := range []string{"container", "volume"} {
			format := "{{.Name}}"
			name := volumeName(id)
			args := []string{kind, "ls"}
			if kind == "container" {
				format = "{{.Names}}"
				name = containerName(id)
				args = append(args, "--all")
			}
			args = append(args, "--filter", "name=^"+name+"$", "--format", format)
			found, err := m.command(ctx, args...)
			if err != nil || strings.TrimSpace(found) != "" {
				return protocol.WorkspaceResult{}, errors.New("TRANSFER_TARGET_EXISTS")
			}
		}
		return success(map[string]any{"aborted": true})
	}
	if input.Action == "release" && known && state.TransferID == "" {
		if err := m.updateState(id, func(s *State) error { s.TransferLast = input.ID; return nil }); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		return success(map[string]any{"released": true, "running": false})
	}
	if input.Action == "cleanup" && known && (state.TransferID == input.ID || state.TransferLast == input.ID) {
		if err := m.removeTransferResource(ctx, id, input.ID, "volume", "tyravex-transfer-"+input.ID); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		return success(map[string]any{"cleaned": true})
	}
	if !known || state.Configuration == nil || (state.TransferID != "" && state.TransferID != input.ID) {
		return protocol.WorkspaceResult{}, errors.New("TRANSFER_BINDING_INVALID")
	}
	if input.Action == "freeze" {
		if err := m.ensureTransferBackupVolume(ctx, id); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		if !state.Ready || state.SoftwarePending != "" || state.MinecraftPending != "" {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_SOURCE_UNAVAILABLE")
		}
		policy, err := m.command(ctx, "container", "inspect", "--format", "{{.HostConfig.RestartPolicy.Name}}", containerName(id))
		if err != nil {
			return protocol.WorkspaceResult{}, err
		}
		if err = m.updateState(id, func(s *State) error {
			s.TransferID = input.ID
			s.TransferRole = "outgoing"
			s.TransferRestart = strings.TrimSpace(policy)
			return nil
		}); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		if _, err = m.command(ctx, "container", "update", "--restart", "no", containerName(id)); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		if err = m.Stop(ctx, id); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
		if err != nil || strings.TrimSpace(running) != "false" {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_STOP_UNCONFIRMED")
		}
		return success(map[string]any{"stopped": true})
	}
	if state.TransferID != input.ID {
		return protocol.WorkspaceResult{}, errors.New("TRANSFER_BINDING_INVALID")
	}
	if input.Action == "release" {
		if state.TransferRole != "outgoing" {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_BINDING_INVALID")
		}
		policy := state.TransferRestart
		if policy != "no" && policy != "always" && policy != "unless-stopped" && policy != "on-failure" {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_STATE_INVALID")
		}
		if _, err := m.command(ctx, "container", "update", "--restart", policy, containerName(id)); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		if err := m.updateState(id, func(s *State) error {
			s.TransferID = ""
			s.TransferRole = ""
			s.TransferRestart = ""
			s.TransferLast = input.ID
			return nil
		}); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		return success(map[string]any{"released": true, "running": false})
	}
	if input.Action == "abort" {
		if state.TransferRole != "incoming" {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_BINDING_INVALID")
		}
		// Only objects created with this exact migration label may be discarded.
		for _, resource := range []struct{ kind, name string }{{"container", containerName(id)}, {"volume", volumeName(id)}, {"volume", "tyravex-backups-" + id}, {"volume", "tyravex-transfer-" + input.ID}} {
			if err := m.removeTransferResource(ctx, id, input.ID, resource.kind, resource.name); err != nil {
				return protocol.WorkspaceResult{}, err
			}
		}
		if err := os.Remove(filepath.Join(m.store.directory, id+".json")); err != nil && !os.IsNotExist(err) {
			return protocol.WorkspaceResult{}, err
		}
		m.mu.Lock()
		delete(m.states, id)
		m.mu.Unlock()
		return success(map[string]any{"aborted": true})
	}
	if input.Action == "adopt" {
		if state.TransferRestored&1 == 0 || (state.TransferCopyBackups && state.TransferRestored&2 == 0) {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_VERIFICATION_REQUIRED")
		}
		if state.TransferRole != "incoming" {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_BINDING_INVALID")
		}
		allowed := map[string]bool{}
		for _, variable := range state.Configuration.Variables {
			allowed[variable.Key] = true
			if variable.Required && input.Environment[variable.Key] == "" {
				return protocol.WorkspaceResult{}, errors.New("TRANSFER_ENVIRONMENT_INVALID")
			}
		}
		for key, value := range input.Environment {
			if !allowed[key] || strings.ContainsAny(value, "\r\n\x00") {
				return protocol.WorkspaceResult{}, errors.New("TRANSFER_ENVIRONMENT_INVALID")
			}
		}
		if err := m.createRuntime(ctx, *state.Configuration, input.Environment, state.Fingerprint); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		// The new container is stopped and cannot auto-start before panel cutover.
		if _, err := m.command(ctx, "container", "update", "--restart", "no", containerName(id)); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		if err := m.updateState(id, func(s *State) error { s.Ready = true; s.Prepared = true; return nil }); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		return success(map[string]any{"adopted": true, "running": false})
	}
	if input.Action == "activate" {
		if state.TransferRole != "incoming" || !state.Ready {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_BINDING_INVALID")
		}
		if err := m.ownedContainer(ctx, id); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
		if err != nil || strings.TrimSpace(running) != "false" {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_TARGET_NOT_STOPPED")
		}
		if _, err = m.command(ctx, "container", "update", "--restart", "unless-stopped", containerName(id)); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		if err = m.updateState(id, func(s *State) error { s.TransferID = ""; s.TransferRole = ""; s.TransferLast = input.ID; return nil }); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		return success(map[string]any{"activated": true, "running": false})
	}
	if input.Action == "export" || input.Action == "read" || input.Action == "write" || input.Action == "verify" || input.Action == "restore" {
		outgoing := input.Action == "export" || input.Action == "read"
		if (outgoing && state.TransferRole != "outgoing") || (!outgoing && state.TransferRole != "incoming") {
			return protocol.WorkspaceResult{}, errors.New("TRANSFER_BINDING_INVALID")
		}
		if outgoing {
			running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
			if err != nil || strings.TrimSpace(running) != "false" {
				return protocol.WorkspaceResult{}, errors.New("TRANSFER_STOP_UNCONFIRMED")
			}
		}
		if err := m.createTransferVolume(ctx, id, input.ID, "tyravex-transfer-"+input.ID); err != nil {
			return protocol.WorkspaceResult{}, err
		}
		limit := state.DiskMB * 1048576
		if input.Scope == "backups" {
			limit = workspacefs.TransferMaxBytes
		}
		if limit > workspacefs.TransferMaxBytes {
			limit = workspacefs.TransferMaxBytes
		}
		result, err := m.workspaceHelper(ctx, *state.Configuration, request.RequestID, workspacefs.Request{Operation: "transfer." + input.Action, Transfer: input, MaxBytes: limit})
		if err == nil && result.OK && input.Action == "restore" {
			flag := uint8(1)
			if input.Scope == "backups" {
				flag = 2
			}
			err = m.updateState(id, func(s *State) error { s.TransferRestored |= flag; return nil })
		}
		return result, err
	}
	return protocol.WorkspaceResult{}, errors.New("TRANSFER_INVALID_REQUEST")
}

func (m *Manager) createTransferVolume(ctx context.Context, id, transferID, name string) error {
	found, err := m.command(ctx, "volume", "ls", "--filter", "name=^"+name+"$", "--format", "{{.Name}}")
	if err != nil {
		return err
	}
	if strings.TrimSpace(found) == "" {
		args := append([]string{"volume", "create"}, m.labels(id)...)
		args = append(args, "--label", "dev.tyravex.transfer="+transferID, name)
		if _, err = m.command(ctx, args...); err != nil {
			return err
		}
	}
	output, err := m.command(ctx, "volume", "inspect", "--format", "{{json .Labels}}", name)
	var labels map[string]string
	if err != nil || json.Unmarshal([]byte(output), &labels) != nil || labels["dev.tyravex.node"] != m.nodeID || labels["dev.tyravex.service"] != id || labels["dev.tyravex.transfer"] != transferID {
		return errors.New("TRANSFER_VOLUME_OWNERSHIP_MISMATCH")
	}
	return nil
}

func (m *Manager) removeTransferResource(ctx context.Context, id, transferID, kind, name string) error {
	format := "{{json .Labels}}"
	if kind == "container" {
		format = "{{json .Config.Labels}}"
	}
	output, err := m.command(ctx, kind, "inspect", "--format", format, name)
	if err != nil { // A missing object is idempotent, but daemon errors are not evidence of absence.
		format = "{{.Name}}"
		if kind == "container" {
			format = "{{.Names}}"
		}
		args := []string{kind, "ls"}
		if kind == "container" {
			args = append(args, "--all")
		}
		args = append(args, "--filter", "name=^"+name+"$", "--format", format)
		found, e := m.command(ctx, args...)
		if e != nil {
			return e
		}
		if strings.TrimSpace(found) == "" {
			return nil
		}
		return err
	}
	var labels map[string]string
	if json.Unmarshal([]byte(output), &labels) != nil || labels["dev.tyravex.node"] != m.nodeID || labels["dev.tyravex.service"] != id || labels["dev.tyravex.transfer"] != transferID {
		return errors.New("TRANSFER_VOLUME_OWNERSHIP_MISMATCH")
	}
	args := []string{kind, "rm"}
	if kind == "container" {
		args = append(args, "--force")
	}
	args = append(args, name)
	_, err = m.command(ctx, args...)
	return err
}

func (m *Manager) ensureTransferBackupVolume(ctx context.Context, id string) error {
	name := "tyravex-backups-" + id
	found, err := m.command(ctx, "volume", "ls", "--filter", "name=^"+name+"$", "--format", "{{.Name}}")
	if err != nil {
		return err
	}
	if strings.TrimSpace(found) == "" {
		args := append([]string{"volume", "create"}, m.labels(id)...)
		args = append(args, name)
		if _, err = m.command(ctx, args...); err != nil {
			return err
		}
	}
	output, err := m.command(ctx, "volume", "inspect", "--format", "{{json .Labels}}", name)
	var labels map[string]string
	if err != nil || json.Unmarshal([]byte(output), &labels) != nil || labels["dev.tyravex.node"] != m.nodeID || labels["dev.tyravex.service"] != id {
		return errors.New("TRANSFER_VOLUME_OWNERSHIP_MISMATCH")
	}
	return nil
}
