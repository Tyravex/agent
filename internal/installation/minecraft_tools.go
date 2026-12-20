package installation

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type minecraftJournal struct {
	ID        string                   `json:"id"`
	ServiceID string                   `json:"serviceId"`
	NodeID    string                   `json:"nodeId"`
	Operation string                   `json:"operation"`
	Status    string                   `json:"status"`
	BackupID  string                   `json:"backupId,omitempty"`
	Result    protocol.WorkspaceResult `json:"result"`
}

func (m *Manager) saveMinecraftJournal(j minecraftJournal) error {
	if !protocol.ValidWorkspaceID(j.ID) || j.NodeID != m.nodeID || !safeServiceID.MatchString(j.ServiceID) {
		return errors.New("MC_JOURNAL_INVALID")
	}
	directory := filepath.Join(m.store.directory, "minecraft-tools")
	if e := os.MkdirAll(directory, 0700); e != nil {
		return e
	}
	info, e := os.Lstat(directory)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("MC_JOURNAL_INVALID")
	}
	data, e := json.Marshal(j)
	if e != nil {
		return e
	}
	file, e := os.CreateTemp(directory, ".operation-")
	if e != nil {
		return e
	}
	name := file.Name()
	defer os.Remove(name)
	_ = file.Chmod(0600)
	_, e = file.Write(data)
	if e == nil {
		e = file.Sync()
	}
	closeErr := file.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, filepath.Join(directory, j.ID+".json"))
}
func (m *Manager) loadMinecraftJournal(id, serviceID string) (minecraftJournal, error) {
	var j minecraftJournal
	if !protocol.ValidWorkspaceID(id) {
		return j, errors.New("MC_JOURNAL_INVALID")
	}
	directory := filepath.Join(m.store.directory, "minecraft-tools")
	parent, e := os.Lstat(directory)
	if e != nil {
		return j, e
	}
	if !parent.IsDir() || parent.Mode()&os.ModeSymlink != 0 {
		return j, errors.New("MC_JOURNAL_INVALID")
	}
	name := filepath.Join(directory, id+".json")
	info, e := os.Lstat(name)
	if e != nil {
		return j, e
	}
	if !info.Mode().IsRegular() || info.Size() > 1048576 {
		return j, errors.New("MC_JOURNAL_INVALID")
	}
	data, e := os.ReadFile(name)
	if e != nil || json.Unmarshal(data, &j) != nil || j.ID != id || j.ServiceID != serviceID || j.NodeID != m.nodeID {
		return j, errors.New("MC_JOURNAL_INVALID")
	}
	return j, nil
}
func (m *Manager) minecraftTools(ctx context.Context, state State, request protocol.WorkspaceRequest, running bool) (protocol.WorkspaceResult, error) {
	fail := func(code string) (protocol.WorkspaceResult, error) {
		return protocol.WorkspaceResult{OK: false, Error: code}, nil
	}
	if state.Configuration.Project.Kind != "minecraft" && !(state.Configuration.Project.Kind == "minecraft-proxy" && strings.HasPrefix(request.Operation, "minecraft.extensions.")) {
		return fail("MC_UNSUPPORTED_SERVICE")
	}
	token := m.minecraftPresentation.token(state.ServiceID, state.Fingerprint)
	// Workspace already verified ownership and inspected the current process state.
	if request.Operation == "minecraft.status.read" && !running {
		return protocol.WorkspaceResult{OK: true, Data: map[string]any{"state": "stopped", "online": 0, "max": m.minecraftPresentation.maximum(token), "measuredAt": time.Now().UTC().Format(time.RFC3339)}}, nil
	}
	if !m.WorkspaceEnabled() {
		return fail("MC_UNSUPPORTED_SERVICE")
	}
	helper := func(operation string) (protocol.WorkspaceResult, error) {
		result, err := m.workspaceHelper(ctx, *state.Configuration, request.RequestID, workspacefs.Request{Operation: operation, Args: request.Args, MinecraftLive: running, MaxBytes: state.DiskMB * 1048576, ProjectDirectory: "."})
		if err == nil && result.OK {
			m.minecraftPresentation.remember(token, operation, result.Data)
		}
		return result, err
	}
	if workspaceRead(request.Operation) {
		result, e := helper(request.Operation)
		if e == nil && result.OK && request.Operation == "minecraft.diagnostics.read" {
			last := state.MinecraftPending
			if last == "" {
				last = state.MinecraftLast
			}
			if last != "" {
				if journal, err := m.loadMinecraftJournal(last, state.ServiceID); err == nil {
					if state.MinecraftPending == last && (journal.Status == "COMPLETED" || journal.Status == "FAILED") {
						m.mu.Lock()
						_, busy := m.active[state.ServiceID]
						m.mu.Unlock()
						if !busy {
							if err := m.updateState(state.ServiceID, func(s *State) error {
								if s.MinecraftPending == last {
									s.MinecraftPending = ""
								}
								return nil
							}); err == nil {
								state.MinecraftPending = ""
							}
						}
					}
					result.Data["lastOperation"] = journal
					result.Data["recoveryRequired"] = state.MinecraftPending != ""
				}
			}
		}
		return result, e
	}
	if request.Args.Tool == nil {
		return fail("MC_INVALID_REQUEST")
	}
	if request.Operation == "minecraft.recovery.acknowledge" {
		if state.MinecraftPending != "" {
			bound := false
			for _, id := range request.Args.Tool.RequestIDs {
				bound = bound || id == state.MinecraftPending
			}
			if !bound {
				return fail("MC_RECOVERY_REQUIRED")
			}
		}
		for _, id := range request.Args.Tool.RequestIDs {
			if !protocol.ValidWorkspaceID(id) {
				return fail("MC_INVALID_REQUEST")
			}
			j, e := m.loadMinecraftJournal(id, state.ServiceID)
			if os.IsNotExist(e) {
				j = minecraftJournal{ID: id, ServiceID: state.ServiceID, NodeID: m.nodeID, Operation: "minecraft.recovery.acknowledge"}
			} else if e != nil {
				return fail("MC_JOURNAL_INVALID")
			}
			if j.Status != "COMPLETED" && j.Status != "FAILED" {
				j.Status = "FAILED"
				j.Result = protocol.WorkspaceResult{OK: false, Error: "MC_OUTCOME_ACKNOWLEDGED"}
				if e = m.saveMinecraftJournal(j); e != nil {
					return fail("MC_JOURNAL_FAILED")
				}
			}
		}
		if e := m.updateState(state.ServiceID, func(s *State) error { s.MinecraftPending = ""; return nil }); e != nil {
			return fail("MC_JOURNAL_FAILED")
		}
		return protocol.WorkspaceResult{OK: true, Data: map[string]any{"acknowledged": true, "requestIds": request.Args.Tool.RequestIDs}}, nil
	}
	if state.MinecraftPending != "" {
		return fail("MC_RECOVERY_REQUIRED")
	}
	if existing, e := m.loadMinecraftJournal(request.RequestID, state.ServiceID); e == nil {
		if existing.Status == "COMPLETED" || existing.Status == "FAILED" {
			return existing.Result, nil
		}
		return fail("MC_RECOVERY_REQUIRED")
	} else if !os.IsNotExist(e) {
		return fail("MC_JOURNAL_INVALID")
	}
	if running && request.Operation != "minecraft.player.action" {
		return fail("MC_STOP_REQUIRED")
	}
	journal := minecraftJournal{ID: request.RequestID, ServiceID: state.ServiceID, NodeID: m.nodeID, Operation: request.Operation, Status: "EXECUTING"}
	if request.Operation == "minecraft.world.delete" || request.Operation == "minecraft.world.activate" {
		snapshot, e := helper("minecraft.worlds.read")
		if e != nil || !snapshot.OK {
			return fail("MC_WORLD_INVALID")
		}
		if snapshot.Data["revision"] != request.Args.Tool.Revision {
			return fail("FILE_REVISION_CHANGED")
		}
		found := false
		if worlds, ok := snapshot.Data["worlds"].([]any); ok {
			for _, entry := range worlds {
				world, ok := entry.(map[string]any)
				if ok && world["name"] == request.Args.Tool.Name {
					found = true
					if request.Operation == "minecraft.world.delete" && world["active"] == true {
						return fail("MC_ACTIVE_WORLD")
					}
				}
			}
		}
		if !found {
			return fail("MC_WORLD_NOT_FOUND")
		}
	}
	if request.Operation == "minecraft.world.delete" || request.Operation == "minecraft.world.activate" || request.Operation == "minecraft.extensions.apply" {
		backup, e := helper("backup.create")
		if e != nil || !backup.OK {
			return fail("MC_BACKUP_FAILED")
		}
		record, ok := backup.Data["backup"].(map[string]any)
		if !ok {
			return fail("MC_BACKUP_FAILED")
		}
		id, _ := record["id"].(string)
		if !protocol.ValidWorkspaceID(id) {
			return fail("MC_BACKUP_FAILED")
		}
		journal.BackupID = id
		verified, e := m.workspaceHelper(ctx, *state.Configuration, request.RequestID, workspacefs.Request{Operation: "backup.verify", MaxBytes: state.DiskMB * 1048576, Args: workspacefs.Args{BackupID: id}})
		if e != nil || !verified.OK {
			return fail("MC_BACKUP_FAILED")
		}
	}
	if e := m.saveMinecraftJournal(journal); e != nil {
		return fail("MC_JOURNAL_FAILED")
	}
	if e := m.updateState(state.ServiceID, func(s *State) error { s.MinecraftPending = journal.ID; s.MinecraftLast = journal.ID; return nil }); e != nil {
		return fail("MC_JOURNAL_FAILED")
	}
	if request.Operation != "minecraft.player.action" {
		m.invalidateMinecraftPublicStatus(state.ServiceID)
		defer m.invalidateMinecraftPublicStatus(state.ServiceID)
	}
	result, e := helper(request.Operation)
	if e != nil || result.Error == "MC_OUTCOME_UNKNOWN" {
		return fail("MC_OUTCOME_UNKNOWN")
	}
	if result.Data == nil {
		result.Data = map[string]any{}
	}
	result.Data["operationId"] = journal.ID
	if journal.BackupID != "" {
		result.Data["backupId"] = journal.BackupID
	}
	journal.Status = "FAILED"
	if result.OK {
		journal.Status = "COMPLETED"
	}
	journal.Result = result
	if e = m.saveMinecraftJournal(journal); e != nil {
		return fail("MC_OUTCOME_UNKNOWN")
	}
	if e = m.updateState(state.ServiceID, func(s *State) error { s.MinecraftPending = ""; return nil }); e != nil {
		return fail("MC_OUTCOME_UNKNOWN")
	}
	if !strings.Contains(request.Operation, "player.") {
		m.invalidateMetricSample(state.ServiceID)
	}
	return result, nil
}
