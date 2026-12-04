package serviceops

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var safeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

type FileStore struct{ directory string }

func NewFileStore(directory string) (*FileStore, error) {
	if !filepath.IsAbs(directory) {
		return nil, errors.New("runtime state directory must be absolute")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	i, err := os.Lstat(directory)
	if err != nil || !i.IsDir() || i.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("unsafe runtime state directory")
	}
	return &FileStore{directory}, nil
}
func (s *FileStore) Load(id string) (Record, error) {
	if !safeID.MatchString(id) {
		return Record{}, errors.New("invalid service id")
	}
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return Record{}, err
	}
	defer root.Close()
	f, err := root.Open(id + ".json")
	if os.IsNotExist(err) {
		return Record{}, nil
	}
	if err != nil {
		return Record{}, err
	}
	defer f.Close()
	i, err := f.Stat()
	if err != nil || i.Size() > 1048576 {
		return Record{}, errors.New("invalid runtime state")
	}
	var r Record
	if err = json.NewDecoder(f).Decode(&r); err != nil {
		return Record{}, err
	}
	if !valid(r.Policy) || r.Policy.ServiceID != id || len(r.Events) > 1000 {
		return Record{}, errors.New("invalid runtime state")
	}
	return r, nil
}
func (s *FileStore) Save(id string, r Record) error {
	if !safeID.MatchString(id) || r.Policy.ServiceID != id {
		return errors.New("invalid service id")
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.directory, ".runtime-*")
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
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(s.directory, id+".json"))
}
