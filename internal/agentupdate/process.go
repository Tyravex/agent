package agentupdate

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/buildinfo"
	"github.com/Tyravex/agent/internal/config"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Process struct {
	cmd     *exec.Cmd
	done    chan error
	cleanup func()
}

func Binary(directory string) string {
	name := "tyravex-agent"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(directory, name)
}
func Identity(ctx context.Context, directory string) (buildinfo.Info, error) {
	var info buildinfo.Info
	stat, err := os.Lstat(Binary(directory))
	if err != nil || !stat.Mode().IsRegular() {
		return info, errors.New("PACKAGE_INVALID")
	}
	command := exec.CommandContext(ctx, Binary(directory), "version", "--json")
	data, err := command.Output()
	if err != nil || len(data) > 8192 || json.Unmarshal(data, &info) != nil {
		return info, errors.New("PACKAGE_INVALID")
	}
	return info, nil
}
func Start(directory, working string) (*Process, error) {
	command := exec.Command(Binary(directory))
	command.Dir = working
	command.Env = os.Environ()
	// The SFTP helper must move together with the managed release, including Docker Desktop.
	command.Env = append(command.Env, "TYRAVEX_SFTP_HELPER="+filepath.Join(directory, "tyravex-sftp-linux-"+runtime.GOARCH))
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	cleanup, err := startChild(command)
	if err != nil {
		return nil, err
	}
	process := &Process{cmd: command, done: make(chan error, 1), cleanup: cleanup}
	go func() { process.done <- command.Wait(); close(process.done) }()
	return process, nil
}
func (p *Process) Stop() {
	if p == nil {
		return
	}
	defer p.cleanup()
	if err := p.cmd.Process.Signal(os.Interrupt); err != nil {
		_ = p.cmd.Process.Kill()
	}
	select {
	case <-p.done:
		return
	case <-time.After(15 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}
func Health(ctx context.Context, cfg config.Config) (buildinfo.Info, error) {
	var info buildinfo.Info
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+cfg.APIListen+"/api/v1/status", nil)
	if err != nil {
		return info, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIToken)
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }}
	response, err := client.Do(req)
	if err != nil {
		return info, err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return info, errors.New("health unavailable")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 16385))
	if err != nil || len(data) > 16384 {
		return info, errors.New("health invalid")
	}
	var result struct {
		Version        buildinfo.Info `json:"version"`
		NodeID         string         `json:"nodeId"`
		OwnershipState string         `json:"ownershipState"`
	}
	if json.Unmarshal(data, &result) != nil || result.NodeID != cfg.NodeID || (cfg.ServicesEnabled && strings.ToUpper(result.OwnershipState) != "READY") {
		return info, errors.New("health pending")
	}
	return result.Version, nil
}
