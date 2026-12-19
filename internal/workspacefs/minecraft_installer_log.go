package workspacefs

import (
	"io"
	"os"
)

func preserveMinecraftInstallerLog(root, stage *os.Root) error {
	source, err := stage.Open("installer.log")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer source.Close()
	const name = ".tyravex-installer.log"
	if err = check(root, name, true, false); err != nil {
		return err
	}
	target, err := root.OpenFile(name, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, io.LimitReader(source, 1048576))
	if err == nil {
		err = target.Chmod(0600)
	}
	if err == nil {
		err = target.Chown(1000, 1000)
	}
	closeErr := target.Close()
	if err != nil {
		return err
	}
	return closeErr
}
