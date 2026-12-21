package installation

import (
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

var safeServiceID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

type State struct {
	TransferRestored         uint8                             `json:"transferRestored,omitempty"`
	TransferCopyBackups      bool                              `json:"transferCopyBackups,omitempty"`
	TransferLast             string                            `json:"transferLast,omitempty"`
	TransferID               string                            `json:"transferId,omitempty"`
	TransferRole             string                            `json:"transferRole,omitempty"`
	TransferRestart          string                            `json:"transferRestart,omitempty"`
	MinecraftPending         string                            `json:"minecraftPending,omitempty"`
	MinecraftLast            string                            `json:"minecraftLast,omitempty"`
	SoftwarePending          string                            `json:"softwarePending,omitempty"`
	SoftwareLast             string                            `json:"softwareLast,omitempty"`
	SoftwareIdentity         map[string]any                    `json:"softwareIdentity,omitempty"`
	SoftwareSourceRevision   uint64                            `json:"softwareSourceRevision,omitempty"`
	SoftwareIdentityRevision uint64                            `json:"softwareIdentityRevision,omitempty"`
	RuntimeEdited            bool                              `json:"runtimeEdited,omitempty"`
	UsedDiskBytes            *int64                            `json:"usedDiskBytes,omitempty"`
	Configuration            *protocol.ServiceInstallPayloadV2 `json:"configuration,omitempty"`
	Prepared                 bool                              `json:"prepared,omitempty"`
	AppliedSHA               string                            `json:"appliedSha,omitempty"`
	UploadedPaths            []string                          `json:"uploadedPaths,omitempty"`
	ServiceID                string                            `json:"serviceId"`
	NodeID                   string                            `json:"nodeId"`
	Fingerprint              string                            `json:"fingerprint"`
	Image                    string                            `json:"image"`
	Commit                   string                            `json:"commit"`
	DiskMB                   int64                             `json:"diskMb"`
	Ready                    bool                              `json:"ready"`
	DiskExceeded             bool                              `json:"diskExceeded"`
}
type stateStore struct {
	directory string
	mu        sync.Mutex
}

func newStateStore(directory string) (*stateStore, error) {
	if !filepath.IsAbs(directory) {
		return nil, errors.New("service state directory must be absolute")
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absolute, 0700); err != nil {
		return nil, errors.New("service state storage unavailable")
	}
	info, err := os.Lstat(absolute)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("unsafe service state directory")
	}
	return &stateStore{directory: absolute}, nil
}
func (s *stateStore) save(state State) error {
	if !safeServiceID.MatchString(state.ServiceID) {
		return errors.New("invalid state identity")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(s.directory, ".state-*")
	if err != nil {
		return errors.New("service state storage unavailable")
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err = temporary.Chmod(0600); err == nil {
		_, err = temporary.Write(data)
	}
	if err == nil {
		err = temporary.Sync()
	}
	closeErr := temporary.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return errors.New("service state persistence failed")
	}
	if err = os.Rename(name, filepath.Join(s.directory, state.ServiceID+".json")); err != nil {
		return errors.New("service state persistence failed")
	}
	return nil
}
func (s *stateStore) loadAll(nodeID string) (map[string]State, error) {
	entries, err := os.ReadDir(s.directory)
	if err != nil {
		return nil, err
	}
	states := make(map[string]State)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil, errors.New("unsafe service state file")
		}
		data, err := os.ReadFile(filepath.Join(s.directory, entry.Name()))
		if err != nil || len(data) > 131072 {
			return nil, errors.New("invalid service state file")
		}
		var state State
		if json.Unmarshal(data, &state) != nil || !safeServiceID.MatchString(state.ServiceID) || entry.Name() != state.ServiceID+".json" || state.Fingerprint == "" || state.DiskMB < 1 {
			return nil, errors.New("invalid service state record")
		}
		if state.NodeID == nodeID {
			states[state.ServiceID] = state
		}
	}
	return states, nil
}
