package software

import (
	"os"
	"sync"
)

// Drain compiler output without retaining unbounded data in memory or on disk.
type InstallerLog struct {
	file      *os.File
	remaining int
	mu        sync.Mutex
}

func NewInstallerLog(root *os.Root) (*InstallerLog, error) {
	file, err := root.OpenFile("installer.log", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	return &InstallerLog{file: file, remaining: 1048576}, nil
}
func (log *InstallerLog) Write(data []byte) (int, error) {
	log.mu.Lock()
	defer log.mu.Unlock()
	count := len(data)
	keep := min(count, log.remaining)
	if keep > 0 {
		if _, err := log.file.Write(data[:keep]); err != nil {
			return 0, err
		}
		log.remaining -= keep
	}
	return count, nil
}
func (log *InstallerLog) Close() error { return log.file.Close() }
