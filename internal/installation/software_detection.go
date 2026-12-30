package installation

import (
	"context"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"maps"
)

func (m *Manager) detectSoftware(ctx context.Context, state State, id string, force bool) (protocol.WorkspaceResult, error) {
	if err := m.softwareVolume(ctx, state.ServiceID); err != nil {
		return protocol.WorkspaceResult{}, err
	}
	data := map[string]any{"engine": state.Configuration.Catalog.Install.Mode}
	cached := !force && state.SoftwareIdentity != nil && state.SoftwareSourceRevision == state.SoftwareIdentityRevision
	if cached {
		data = maps.Clone(state.SoftwareIdentity)
	} else if state.Configuration.Project.Kind == "minecraft" || state.Configuration.Project.Kind == "minecraft-proxy" {
		result, e := m.workspaceHelper(ctx, *state.Configuration, id, workspacefs.Request{Operation: "software.detect"})
		if e != nil || !result.OK {
			if state.SoftwarePending == "" {
				return result, e
			}
			data["engine"] = "custom"
		} else {
			data = result.Data
		}
		if state.Configuration.Project.Kind == "minecraft" && data["sha1"] == state.Configuration.Project.SHA1 {
			data["engine"] = "vanilla"
		}
	} else if state.Configuration.Project.Kind == "native-game" {
		data["engine"] = "native-game"
	} else if state.Configuration.Project.Kind == "steam" {
		data["engine"] = "valheim"
		if _, ok := steamgames.Lookup(state.Configuration.Egg.Key); ok {
			data["engine"] = "steam-game"
		}
		if state.Configuration.Project.AppID == 294420 {
			data["engine"] = "7-days-to-die"
		}
	}
	if !cached {
		if state.SoftwareIdentity != nil && state.SoftwareIdentity["sha1"] != nil && state.SoftwareIdentity["sha1"] != data["sha1"] {
			data["changed"] = true
		}
		identity := maps.Clone(data)
		_ = m.updateState(state.ServiceID, func(current *State) error {
			if current.SoftwareSourceRevision == state.SoftwareSourceRevision {
				current.SoftwareIdentity = identity
				current.SoftwareIdentityRevision = state.SoftwareSourceRevision
			}
			return nil
		})
	}
	last := state.SoftwarePending
	if last == "" {
		last = state.SoftwareLast
	}
	if last != "" {
		if journal, e := m.loadSoftware(last, state.ServiceID); e == nil {
			m.mu.Lock()
			_, busy := m.active[state.ServiceID]
			m.mu.Unlock()
			data["softwareOperation"] = map[string]any{"id": journal.PlanID, "status": journal.Status, "backupId": journal.BackupID, "result": journal.Result, "active": busy}
			if state.SoftwarePending == last && journal.Status == "COMPLETED" && journal.After != nil {
				m.mu.Lock()
				_, busy := m.active[state.ServiceID]
				m.mu.Unlock()
				if !busy {
					_ = m.setState(*journal.After)
				}
			}
		}
	}
	return protocol.WorkspaceResult{OK: true, Data: data}, nil
}
