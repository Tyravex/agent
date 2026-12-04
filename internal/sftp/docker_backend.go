package sftp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var serviceID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

type DockerBackend struct {
	DockerBinary string
	DockerHost   string
	HelperPath   string
	Image        string
	// Check must verify current ownership, installation/software/recovery and disk gates.
	// Writable sessions require a stopped service. It must not return client-controlled paths.
	Check func(context.Context, Grant) (volume string, release func(), err error)
}

func (d *DockerBackend) arguments(g Grant, volume, name string) ([]string, error) {
	if !serviceID.MatchString(g.ServiceID) || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`).MatchString(volume) || !filepath.IsAbs(d.HelperPath) || strings.ContainsAny(d.HelperPath, ",\x00\n") || d.Image == "" || strings.HasPrefix(d.Image, "-") || strings.ContainsAny(d.Image, " \x00\r\n") {
		return nil, errors.New("invalid SFTP helper configuration")
	}
	i, err := os.Lstat(d.HelperPath)
	if err != nil || !i.Mode().IsRegular() {
		return nil, errors.New("SFTP helper unavailable")
	}
	data, _ := json.Marshal(g)
	mount := "type=volume,src=" + volume + ",dst=/data"
	if !g.Writable {
		mount += ",readonly"
	}
	args := []string{}
	if d.DockerHost != "" {
		args = append(args, "--host", d.DockerHost)
	}
	args = append(args, "run", "--rm", "--interactive", "--name", name, "--label", "tyravex.sftp-helper=true", "--network", "none", "--read-only", "--pids-limit", "32", "--memory", "128m", "--cpus", "0.5", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--mount", mount, "--mount", "type=bind,src="+d.HelperPath+",dst=/opt/tyravex-sftp,readonly", "--env", "TYRAVEX_SFTP_GRANT="+string(data), "--entrypoint", "/opt/tyravex-sftp", d.Image)
	return args, nil
}
func (d *DockerBackend) Serve(ctx context.Context, stream io.ReadWriteCloser, grant Grant) error {
	if d.Check == nil {
		return errors.New("SFTP runtime guard unavailable")
	}
	volume, release, err := d.Check(ctx, grant)
	if err != nil {
		return errors.New("SFTP service unavailable")
	}
	if release != nil {
		defer release()
	}
	name := "tyravex-sftp-" + strings.ReplaceAll(leaseID(), "-", "")
	args, err := d.arguments(grant, volume, name)
	if err != nil {
		return err
	}
	binary := d.DockerBinary
	if binary == "" {
		binary = "docker"
	}
	command := exec.CommandContext(ctx, binary, args...)
	command.Stdin = stream
	command.Stdout = stream
	command.Stderr = io.Discard
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cleanupArgs := []string{}
		if d.DockerHost != "" {
			cleanupArgs = append(cleanupArgs, "--host", d.DockerHost)
		}
		cleanupArgs = append(cleanupArgs, "rm", "--force", name)
		_ = exec.CommandContext(cleanupCtx, binary, cleanupArgs...).Run()
	}()
	if err = command.Run(); err != nil {
		return errors.New("SFTP helper session closed")
	}
	return nil
}
