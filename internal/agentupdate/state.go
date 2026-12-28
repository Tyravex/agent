package agentupdate

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type State struct {
	WorkerID  string   `json:"workerId"`
	Directory string   `json:"directory"`
	Version   string   `json:"version"`
	Journal   *Journal `json:"journal,omitempty"`
}
type Journal struct {
	Task              Task   `json:"task"`
	PreviousDirectory string `json:"previousDirectory"`
	Phase             string `json:"phase"`
	Progress          int    `json:"progress"`
	ErrorCode         string `json:"errorCode"`
}

func WriteState(root string, state State) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(root, "state-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, filepath.Join(root, "active.json"))
}
func ReadState(root, initial string) (State, error) {
	data, err := os.ReadFile(filepath.Join(root, "active.json"))
	if errors.Is(err, os.ErrNotExist) {
		b := make([]byte, 16)
		if _, err = rand.Read(b); err != nil {
			return State{}, err
		}
		id := hex.EncodeToString(b)
		id = id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:]
		state := State{WorkerID: id, Directory: initial}
		return state, WriteState(root, state)
	}
	if err != nil {
		return State{}, err
	}
	var state State
	if json.Unmarshal(data, &state) != nil || len(state.WorkerID) != 36 || !allowedDirectory(root, initial, state.Directory) {
		return State{}, errors.New("invalid updater state")
	}
	if state.Journal != nil && !allowedDirectory(root, initial, state.Journal.PreviousDirectory) {
		return State{}, errors.New("invalid recovery directory")
	}
	return state, nil
}
func allowedDirectory(root, initial, path string) bool {
	if path == initial {
		return true
	}
	relative, err := filepath.Rel(root, path)
	return err == nil && !strings.ContainsAny(relative, "/\\") && strings.HasPrefix(relative, "release-")
}

// Reject links on every path segment, including a parent of the managed release root.
func SecureDirectory(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("absolute directory required")
	}
	current := filepath.Clean(path)
	for {
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("directory links are refused")
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	return nil
}
