package installation

import (
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"path/filepath"
)

type softwareJournal struct {
	PlanID    string                   `json:"planId"`
	ServiceID string                   `json:"serviceId"`
	NodeID    string                   `json:"nodeId"`
	Status    string                   `json:"status"`
	BackupID  string                   `json:"backupId"`
	Before    State                    `json:"before"`
	After     *State                   `json:"after,omitempty"`
	Result    protocol.WorkspaceResult `json:"result"`
}

func (m *Manager) saveSoftware(j softwareJournal) error {
	if !protocol.ValidWorkspaceID(j.PlanID) || j.NodeID != m.nodeID || !safeServiceID.MatchString(j.ServiceID) {
		return errors.New("SOFTWARE_JOURNAL_INVALID")
	}
	directory := filepath.Join(m.store.directory, "software")
	if e := os.MkdirAll(directory, 0700); e != nil {
		return e
	}
	info, e := os.Lstat(directory)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("SOFTWARE_JOURNAL_INVALID")
	}
	data, e := json.Marshal(j)
	if e != nil {
		return e
	}
	file, e := os.CreateTemp(directory, ".software-")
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
	return os.Rename(name, filepath.Join(directory, j.PlanID+".json"))
}
func (m *Manager) loadSoftware(id, serviceID string) (softwareJournal, error) {
	var j softwareJournal
	if !protocol.ValidWorkspaceID(id) {
		return j, errors.New("SOFTWARE_JOURNAL_INVALID")
	}
	directory := filepath.Join(m.store.directory, "software")
	info, e := os.Lstat(directory)
	if e != nil {
		return j, e
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return j, errors.New("SOFTWARE_JOURNAL_INVALID")
	}
	name := filepath.Join(directory, id+".json")
	info, e = os.Lstat(name)
	if e != nil {
		return j, e
	}
	if !info.Mode().IsRegular() || info.Size() > 524288 {
		return j, errors.New("SOFTWARE_JOURNAL_INVALID")
	}
	data, e := os.ReadFile(name)
	if e != nil || json.Unmarshal(data, &j) != nil || j.PlanID != id || j.NodeID != m.nodeID || j.ServiceID != serviceID {
		return j, errors.New("SOFTWARE_JOURNAL_INVALID")
	}
	return j, nil
}
