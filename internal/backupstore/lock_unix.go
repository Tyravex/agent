//go:build !windows

package backupstore

import (
	"errors"
	"golang.org/x/sys/unix"
	"os"
)

// An OS lock is released after helper termination, unlike a persistent lock marker.
func Lock(root *os.Root) (func(), error) {
	f, err := root.OpenFile(".backup-lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("BACKUP_STORAGE_BUSY")
	}
	return func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN); _ = f.Close() }, nil
}
