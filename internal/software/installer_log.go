package software

import (
	"errors"
	"io"
	"os"
	"sync"
)

const installerLogHead = 512 * 1024
const installerLogTail = 512*1024 - 128

// Keep startup context and the final compiler failure within one MiB. A ring
// avoids rewriting the file on every line after a verbose compiler fills it.
type InstallerLog struct {
	file            *os.File
	remaining       int
	tail            []byte
	next, used      int
	omitted, closed bool
	closeErr        error
	mu              sync.Mutex
}

func NewInstallerLog(root *os.Root) (*InstallerLog, error) {
	file, err := root.OpenFile("installer.log", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	return &InstallerLog{file: file, remaining: installerLogHead, tail: make([]byte, installerLogTail)}, nil
}
func (log *InstallerLog) Write(data []byte) (int, error) {
	log.mu.Lock()
	defer log.mu.Unlock()
	if log.closed {
		return 0, os.ErrClosed
	}
	count := len(data)
	keep := min(count, log.remaining)
	if keep > 0 {
		n, err := log.file.Write(data[:keep])
		log.remaining -= n
		if err != nil {
			return n, err
		}
		if n != keep {
			return n, io.ErrShortWrite
		}
		data = data[keep:]
	}
	if log.used+len(data) > len(log.tail) {
		log.omitted = true
	}
	if len(data) >= len(log.tail) {
		copy(log.tail, data[len(data)-len(log.tail):])
		log.next = 0
		log.used = len(log.tail)
	} else {
		for len(data) > 0 {
			n := min(len(data), len(log.tail)-log.next)
			copy(log.tail[log.next:], data[:n])
			log.next = (log.next + n) % len(log.tail)
			log.used = min(len(log.tail), log.used+n)
			data = data[n:]
		}
	}
	return count, nil
}
func (log *InstallerLog) Close() error {
	log.mu.Lock()
	defer log.mu.Unlock()
	if log.closed {
		return log.closeErr
	}
	log.closed = true
	var failure error
	if log.omitted {
		_, failure = log.file.Write([]byte("\n[Tyravex: intermediate installer output omitted; final diagnostics follow]\n"))
	}
	if failure == nil && log.used > 0 {
		start := 0
		if log.used == len(log.tail) {
			start = log.next
		}
		if _, failure = log.file.Write(log.tail[start:log.used]); failure == nil && start > 0 {
			_, failure = log.file.Write(log.tail[:start])
		}
	}
	log.closeErr = errors.Join(failure, log.file.Close())
	log.tail = nil
	return log.closeErr
}
