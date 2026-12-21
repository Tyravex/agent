package workspacefs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
)

// Recheck a cached export before the first download chunk. The temporary file may
// outlive its creating helper; equal length alone does not establish integrity.
func verifyBackupChecksum(root *os.Root, entry Backup) error {
	if entry.PendingDeletion {
		return errors.New("BACKUP_DELETION_PENDING")
	}
	file, err := root.Open(backupArchiveName(entry))
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || entry.Bytes < 0 || info.Size() != entry.Bytes {
		return errors.New("BACKUP_CHECKSUM_MISMATCH")
	}
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != entry.SHA256 {
		return errors.New("BACKUP_CHECKSUM_MISMATCH")
	}
	return nil
}

func removeStoredBackup(root *os.Root, entry Backup, req Request) error {
	marker := entry.ID + ".deleting"
	// This durable intent is written before any data is removed. A retry or a
	// later explicitly requested prune can finish without advertising a usable copy.
	file, err := root.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		err = file.Sync()
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	} else if !os.IsExist(err) {
		return err
	}
	if entry.Provider == "restic" {
		repository, e := resticRepository(root, req)
		if e != nil {
			return e
		}
		snapshots, e := repository.Snapshots()
		if e != nil {
			return e
		}
		for _, snapshot := range snapshots {
			if snapshot.ID == entry.SnapshotID {
				if e = repository.Forget(entry.SnapshotID); e != nil {
					return e
				}
				break
			}
		}
	}
	if err = root.Remove(backupArchiveName(entry)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err = root.Remove(entry.ID + ".json"); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err = root.Remove(marker); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
