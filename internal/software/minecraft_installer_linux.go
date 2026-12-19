package software

import (
	"os/exec"
	"syscall"
)

func isolateInstaller(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 1000, Gid: 1000}}
}
