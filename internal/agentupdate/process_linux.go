//go:build linux

package agentupdate

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

func startChild(command *exec.Cmd) (func(), error) {
	runtime.LockOSThread()
	command.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := command.Start(); err != nil {
		runtime.UnlockOSThread()
		return nil, err
	}
	return func() { runtime.UnlockOSThread() }, nil
}
func Lock(root string) (func(), error) {
	f, err := os.OpenFile(root+"/worker.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}
