package workspacefs

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Tyravex/agent/internal/backupstore"
)

func backupArchiveName(entry Backup) string {
	if entry.Provider == "restic" {
		return entry.ID + ".export.tar"
	}
	if entry.Format == "tar" {
		return entry.ID + ".tar"
	}
	return entry.ID + ".tar.gz"
}

// Archive validation, Minecraft network policy, and extraction share one reader.
// Restic exports plain tar so content deduplication is not defeated by gzip.
func openBackupArchive(root *os.Root, entry Backup) (*tar.Reader, func(), error) {
	f, err := root.Open(backupArchiveName(entry))
	if err != nil {
		return nil, nil, err
	}
	if entry.Format == "tar" {
		return tar.NewReader(f), func() { _ = f.Close() }, nil
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return tar.NewReader(z), func() { _ = z.Close(); _ = f.Close() }, nil
}

func resticRepository(root *os.Root, req Request) (backupstore.Repository, error) {
	if req.ResticBinary == "" {
		return backupstore.Repository{}, errors.New("BACKUP_ENGINE_UNAVAILABLE")
	}
	directory, err := filepath.Abs(root.Name())
	if err != nil {
		return backupstore.Repository{}, err
	}
	return backupstore.Repository{Binary: req.ResticBinary, Directory: directory}, nil
}

func createStoredBackup(project, backups *os.Root, req Request, scope string) (Backup, error) {
	provider := req.Args.BackupProvider
	if provider == "" {
		provider = req.BackupDefaultProvider
	}
	if provider == "" || provider == "archive" {
		return createScopedBackup(project, backups, req.MaxBytes, false, scope)
	}
	if provider != "restic" {
		return Backup{}, errors.New("BACKUP_PROVIDER_INVALID")
	}
	repository, err := resticRepository(backups, req)
	if err != nil {
		return Backup{}, err
	}
	entry, err := createScopedBackup(project, backups, req.MaxBytes, false, scope, "tar")
	if err != nil {
		return entry, err
	}
	archiveName := backupArchiveName(entry)
	// A failed upload is not presented as a completed deduplicated backup.
	success := false
	defer func() {
		if !success {
			_ = backups.Remove(entry.ID + ".json")
			_ = backups.Remove(archiveName)
		}
	}()
	file, err := backups.Open(archiveName)
	if err != nil {
		return entry, err
	}
	snapshot, err := repository.Put(file, "tyravex-backup:"+entry.ID)
	file.Close()
	if err != nil {
		return entry, err
	}
	entry.Provider, entry.SnapshotID, entry.AddedBytes = "restic", snapshot.ID, snapshot.AddedBytes
	body, err := json.Marshal(entry)
	if err != nil {
		return entry, err
	}
	tmp := entry.ID + ".metadata.tmp"
	if err = backups.WriteFile(tmp, body, 0600); err != nil {
		return entry, err
	}
	defer backups.Remove(tmp)
	if err = backups.Rename(tmp, entry.ID+".json"); err != nil {
		return entry, err
	}
	success = true
	_ = backups.Remove(archiveName)
	return entry, nil
}

type boundedBackupWriter struct {
	destination io.Writer
	remaining   int64
}

func (w *boundedBackupWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, errors.New("BACKUP_TOO_LARGE")
	}
	w.remaining -= int64(len(p))
	return w.destination.Write(p)
}

func prepareStoredBackup(backups *os.Root, entry Backup, req Request) error {
	if entry.PendingDeletion {
		return errors.New("BACKUP_DELETION_PENDING")
	}
	if entry.Provider != "restic" {
		return nil
	}
	if entry.Bytes < 0 || entry.Bytes > req.MaxBytes+512*1024*1024 {
		return errors.New("BACKUP_TOO_LARGE")
	}
	name := backupArchiveName(entry)
	if info, err := backups.Lstat(name); err == nil {
		if !info.Mode().IsRegular() || info.Size() != entry.Bytes {
			return errors.New("BACKUP_CHECKSUM_MISMATCH")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	repository, err := resticRepository(backups, req)
	if err != nil {
		return err
	}
	tmp := entry.ID + ".export.tmp"
	file, err := backups.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { file.Close(); _ = backups.Remove(tmp) }()
	hash := sha256.New()
	err = repository.Dump(entry.SnapshotID, &boundedBackupWriter{destination: io.MultiWriter(file, hash), remaining: entry.Bytes})
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() != entry.Bytes || hex.EncodeToString(hash.Sum(nil)) != entry.SHA256 {
		return errors.New("BACKUP_CHECKSUM_MISMATCH")
	}
	if err = file.Sync(); err != nil {
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return backups.Rename(tmp, name)
}

// Exports are temporary download caches, never another retained snapshot. A
// bounded cache keeps a browser's chunked download from repeatedly dumping Restic.
func cleanBackupExports(root *os.Root) error {
	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && name != "." {
			return fs.SkipDir
		}
		if strings.HasSuffix(name, ".export.tar") || strings.HasSuffix(name, ".export.tmp") {
			info, e := root.Lstat(name)
			if e != nil {
				return e
			}
			if strings.HasSuffix(name, ".export.tmp") || time.Since(info.ModTime()) > 30*time.Minute {
				return root.Remove(name)
			}
		}
		return nil
	})
}

func backupStorageSummary(root *os.Root, items []Backup, req Request) (map[string]any, error) {
	var logical, archives, repository, exports int64
	// Sum complete downloadable archives, including legacy gzip archives, so the baseline
	// remains exact even when older metadata does not record original file sizes.
	for _, entry := range items {
		logical += entry.Bytes
	}
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, e := root.Lstat(name)
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		switch {
		case strings.HasPrefix(name, "restic/"):
			repository += info.Size()
		case strings.HasSuffix(name, ".export.tar") || strings.HasSuffix(name, ".tmp"):
			exports += info.Size()
		case strings.HasSuffix(name, ".tar") || strings.HasSuffix(name, ".tar.gz"):
			archives += info.Size()
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	available := []string{"archive"}
	if req.ResticBinary != "" {
		available = append(available, "restic")
	}
	provider := req.BackupDefaultProvider
	if provider == "" {
		provider = "archive"
	}
	return map[string]any{"defaultProvider": provider, "availableProviders": available, "logicalBytes": logical, "storedBytes": archives + repository, "repositoryBytes": repository, "exportBytes": exports, "measuredAt": time.Now().UTC().Format(time.RFC3339)}, nil
}

func maintainBackupStorage(root *os.Root, req Request) (map[string]any, error) {
	repository, err := resticRepository(root, req)
	if err != nil {
		return nil, err
	}
	if _, err = root.Lstat("restic/config"); os.IsNotExist(err) {
		return map[string]any{"verified": true, "empty": true}, nil
	} else if err != nil {
		return nil, err
	}
	if req.Operation == "backup.prune" {
		items, e := backupList(root)
		if e != nil {
			return nil, e
		}
		for _, entry := range items {
			if entry.PendingDeletion {
				if e = removeStoredBackup(root, entry, req); e != nil {
					return nil, e
				}
			}
		}
		snapshots, e := repository.Snapshots()
		if e != nil {
			return nil, e
		}
		for _, snapshot := range snapshots {
			if len(snapshot.Tags) != 1 || !strings.HasPrefix(snapshot.Tags[0], "tyravex-backup:") {
				continue
			}
			id := strings.TrimPrefix(snapshot.Tags[0], "tyravex-backup:")
			if !backupID.MatchString(id) {
				continue
			}
			// Preserve any existing metadata, even if it is corrupt; maintenance must not guess.
			if _, e = root.Lstat(id + ".json"); os.IsNotExist(e) {
				if e = repository.Forget(snapshot.ID); e != nil {
					return nil, e
				}
			} else if e != nil {
				return nil, e
			}
		}
		if err = repository.Prune(); err != nil {
			return nil, err
		}
	}
	if err = repository.Check(); err != nil {
		return nil, err
	}
	return map[string]any{"verified": true}, nil
}

// Legacy archive metadata intentionally remains valid; snapshots require an exact identity.
func validBackupStorageMetadata(entry Backup) bool {
	if entry.Provider != "" && entry.Provider != "archive" && entry.Provider != "restic" {
		return false
	}
	if entry.Format != "" && entry.Format != "tar" && entry.Format != "tar.gz" {
		return false
	}
	if entry.Provider != "restic" {
		return true
	}
	_, err := hex.DecodeString(entry.SHA256)
	return backupstore.ValidSnapshot(entry.SnapshotID) && entry.Format == "tar" && len(entry.SHA256) == 64 && err == nil && entry.Bytes >= 0 && entry.AddedBytes >= 0
}
