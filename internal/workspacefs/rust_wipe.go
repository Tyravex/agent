package workspacefs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"regexp"
	"sort"

	"github.com/Tyravex/agent/internal/backupstore"
)

var rustMapFile = regexp.MustCompile(`^(?:proceduralmap|barren)[A-Za-z0-9._-]*\.(?:map|sav)(?:\.[0-9]+)?$`)
var rustBlueprintFile = regexp.MustCompile(`^player\.blueprints\.[0-9]+\.db(?:-(?:wal|shm))?$`)

type rustWipeFile struct {
	Name   string
	SHA256 string
	Bytes  int64
}

// Select only reviewed top-level save families. Configs, bans, admins and Rust+ tokens are retained.
func rustWipeFiles(root *os.Root, scope string, limit int64) ([]rustWipeFile, error) {
	if scope != "map" && scope != "map-and-blueprints" {
		return nil, errors.New("RUST_WIPE_SCOPE_INVALID")
	}
	directory, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	names, err := directory.Readdirnames(10001)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(names) > 10000 {
		return nil, errors.New("RUST_WIPE_TOO_MANY_FILES")
	}
	sort.Strings(names)
	result := []rustWipeFile{}
	var total int64
	for _, name := range names {
		if !rustMapFile.MatchString(name) && !(scope == "map-and-blueprints" && rustBlueprintFile.MatchString(name)) {
			continue
		}
		metadata, err := root.Lstat(name)
		if err != nil || !metadata.Mode().IsRegular() {
			return nil, ErrPath
		}
		total += metadata.Size()
		if total > limit {
			return nil, errors.New("BACKUP_TOO_LARGE")
		}
		file, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		digest := sha256.New()
		bytes, err := io.Copy(digest, io.LimitReader(file, metadata.Size()+1))
		file.Close()
		if err != nil || bytes != metadata.Size() {
			return nil, ErrConflict
		}
		result = append(result, rustWipeFile{name, hex.EncodeToString(digest.Sum(nil)), bytes})
	}
	return result, nil
}

// A destructive run creates and verifies a fresh complete project backup under the same reservation.
// An uncertain outcome is never automatically replayed by the panel scheduler.
func runRustWipe(project *os.Root, directory string, req Request) (map[string]any, error) {
	if !req.Args.Force || req.MaxBytes < 1 {
		return nil, errors.New("RUST_WIPE_CONFIRMATION_REQUIRED")
	}
	for _, name := range []string{"server", "server/tyravex"} {
		metadata, err := project.Lstat(name)
		if err != nil || !metadata.IsDir() || metadata.Mode()&os.ModeSymlink != 0 {
			return nil, ErrPath
		}
	}
	identity, err := project.OpenRoot("server/tyravex")
	if err != nil {
		return nil, err
	}
	defer identity.Close()
	files, err := rustWipeFiles(identity, req.Args.Path, req.MaxBytes)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("RUST_WIPE_NO_SAVES")
	}
	backups, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer backups.Close()
	unlock, err := backupstore.Lock(backups)
	if err != nil {
		return nil, err
	}
	defer unlock()
	entry, err := createStoredBackup(project, backups, req, "")
	if err != nil {
		return nil, err
	}
	if entry.Skipped != 0 {
		return nil, errors.New("SOFTWARE_BACKUP_INCOMPLETE")
	}
	if err = prepareStoredBackup(backups, entry, req); err != nil {
		return nil, err
	}
	if entry.Provider == "restic" {
		defer backups.Remove(backupArchiveName(entry))
	}
	if err = validateArchive(backups, entry, req.MaxBytes); err != nil {
		return nil, err
	}
	current, err := rustWipeFiles(identity, req.Args.Path, req.MaxBytes)
	if err != nil {
		return nil, err
	}
	if len(current) != len(files) {
		return nil, ErrConflict
	}
	for i := range files {
		if current[i] != files[i] {
			return nil, ErrConflict
		}
	}
	quarantine := ".tyravex-wipe-" + entry.ID
	if err = identity.Mkdir(quarantine, 0700); err != nil {
		return nil, err
	}
	moved := []string{}
	for _, file := range files {
		if err = identity.Rename(file.Name, quarantine+"/"+file.Name); err != nil {
			// Before deletion starts, roll back every successfully quarantined file.
			for _, name := range moved {
				_ = identity.Rename(quarantine+"/"+name, name)
			}
			_ = identity.Remove(quarantine)
			return nil, errors.New("RUST_WIPE_SAFETY_BACKUP_AVAILABLE")
		}
		moved = append(moved, file.Name)
	}
	for _, name := range moved {
		if err = identity.Remove(quarantine + "/" + name); err != nil {
			return nil, errors.New("RUST_WIPE_SAFETY_BACKUP_AVAILABLE")
		}
	}
	if err = identity.Remove(quarantine); err != nil {
		return nil, err
	}
	return map[string]any{"backup": entry, "scope": req.Args.Path, "removedFiles": len(moved), "verified": true}, nil
}
