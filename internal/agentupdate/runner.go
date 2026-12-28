package agentupdate

import (
	"context"
	"errors"
	"github.com/Tyravex/agent/internal/config"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type Runner struct {
	Root          string
	Initial       string
	Working       string
	Key           []byte
	Config        config.Config
	panel         *Panel
	state         State
	child         *Process
	download      func(context.Context, string, string, string, []byte, func(string, int)) (string, error)
	healthTimeout time.Duration
	interval      time.Duration
}

func (r *Runner) save() error { return WriteState(r.Root, r.state) }
func (r *Runner) phase(ctx context.Context, phase string, progress int, code string) error {
	r.state.Journal.Phase = phase
	r.state.Journal.Progress = progress
	r.state.Journal.ErrorCode = code
	if err := r.save(); err != nil {
		return err
	}
	// The durable journal is authoritative if the Panel restarts or rejects an old session.
	_ = r.panel.Report(ctx, r.state.Journal.Task.ID, phase, progress, code)
	log.Printf("Agent update %s: %s (%d%%)", r.state.Journal.Task.ID, phase, progress)
	return nil
}
func (r *Runner) poll(ctx context.Context) (Poll, error) {
	version := r.state.Version
	healthCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	info, err := Health(healthCtx, r.Config)
	cancel()
	if err == nil {
		version = info.Version
	}
	return r.panel.Poll(ctx, version)
}
func (r *Runner) healthy(ctx context.Context, version string) error {
	check, cancel := context.WithTimeout(ctx, r.healthDeadline())
	defer cancel()
	for {
		select {
		case <-r.child.done:
			return errors.New("HEALTH_FAILED")
		default:
		}
		info, err := Health(check, r.Config)
		if err == nil && info.Version == version && info.OS == runtime.GOOS && info.Arch == runtime.GOARCH {
			poll, err := r.panel.Poll(check, version)
			if err == nil && poll.Connected && poll.ObservedVersion == version {
				return nil
			}
		}
		select {
		case <-check.Done():
			return errors.New("HEALTH_FAILED")
		case <-time.After(r.healthProbeInterval()):
		}
	}
}
func (r *Runner) rollback(ctx context.Context, code string) error {
	if err := r.phase(ctx, "ROLLING_BACK", 85, code); err != nil {
		return err
	}
	r.child.Stop()
	r.child = nil
	r.state.Directory = r.state.Journal.PreviousDirectory
	r.state.Version = r.state.Journal.Task.PreviousVersion
	if err := r.save(); err != nil {
		return err
	}
	child, err := Start(r.state.Directory, r.Working)
	r.child = child
	if err == nil {
		err = r.healthy(ctx, r.state.Version)
	}
	if err != nil {
		_ = r.phase(ctx, "FAILED", 85, "ROLLBACK_FAILED")
		return errors.New("ROLLBACK_FAILED")
	}
	return r.phase(ctx, "ROLLED_BACK", 100, code)
}
func (r *Runner) execute(ctx context.Context, task Task) error {
	if !versionPattern.MatchString(task.Version) || task.PreviousVersion != r.state.Version {
		return errors.New("PACKAGE_INVALID")
	}
	r.state.Journal = &Journal{Task: task, PreviousDirectory: r.state.Directory}
	if err := r.phase(ctx, "DOWNLOADING", 5, ""); err != nil {
		return err
	}
	// Heartbeats outlive a long download; they never execute or replay returned work.
	heartbeat, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(r.pollInterval())
		defer ticker.Stop()
		for {
			select {
			case <-heartbeat.Done():
				return
			case <-ticker.C:
				_, _ = r.panel.Poll(heartbeat, r.state.Journal.Task.PreviousVersion)
			}
		}
	}()
	defer func() { cancel(); <-done }()
	download := r.download
	if download == nil {
		download = Download
	}
	stage, err := download(ctx, r.Root, task.Version, r.panel.Platform, r.Key, func(phase string, n int) { _ = r.phase(ctx, phase, n, "") })
	if err != nil {
		return r.phase(ctx, "FAILED", 0, safeCode(err))
	}
	identityCtx, stop := context.WithTimeout(ctx, 10*time.Second)
	info, err := Identity(identityCtx, stage)
	stop()
	if err != nil || info.Version != task.Version || info.OS != runtime.GOOS || info.Arch != runtime.GOARCH {
		return r.phase(ctx, "FAILED", 0, "PACKAGE_INVALID")
	}
	if err = r.phase(ctx, "INSTALLING", 55, ""); err != nil {
		return err
	}
	r.child.Stop()
	r.child = nil
	r.state.Directory = stage
	r.state.Version = task.Version
	if err = r.save(); err != nil {
		return err
	}
	if err = r.phase(ctx, "RESTARTING", 75, ""); err != nil {
		return err
	}
	r.child, err = Start(stage, r.Working)
	if err != nil {
		return r.rollback(ctx, "HEALTH_FAILED")
	}
	if err = r.phase(ctx, "HEALTH_CHECK", 90, ""); err != nil {
		return err
	}
	if err = r.healthy(ctx, task.Version); err != nil {
		return r.rollback(ctx, "HEALTH_FAILED")
	}
	return r.phase(ctx, "COMPLETED", 100, "")
}
func safeCode(err error) string {
	switch err.Error() {
	case "SIGNATURE_INVALID", "DOWNLOAD_FAILED", "PACKAGE_INVALID":
		return err.Error()
	default:
		return "PACKAGE_INVALID"
	}
}
func (r *Runner) Run(ctx context.Context) error {
	if !filepath.IsAbs(r.Root) || !filepath.IsAbs(r.Initial) || !filepath.IsAbs(r.Working) {
		return errors.New("absolute updater directories required")
	}
	if err := SecureDirectory(r.Initial); err != nil {
		return err
	}
	if err := os.MkdirAll(r.Root, 0700); err != nil {
		return err
	}
	if err := SecureDirectory(r.Root); err != nil {
		return err
	}
	unlock, err := Lock(r.Root)
	if err != nil {
		return errors.New("Agent updater is already running")
	}
	defer unlock()
	if _, err = PublicKey(r.Key); err != nil {
		return err
	}
	r.state, err = ReadState(r.Root, r.Initial)
	if err != nil {
		return err
	}
	r.panel, err = NewPanel(r.Config, r.state.WorkerID, runtime.GOOS+"/"+runtime.GOARCH)
	if err != nil {
		return err
	}
	// A crashed switch is recovered to the exact previous release. Never replay a mutation.
	journal := r.state.Journal
	recovering := journal != nil && (!terminal(journal.Phase) || journal.ErrorCode == "ROLLBACK_FAILED")
	if recovering {
		r.state.Directory = journal.PreviousDirectory
		r.state.Version = journal.Task.PreviousVersion
	}
	if err = SecureDirectory(r.state.Directory); err != nil {
		return err
	}
	identityCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	info, err := Identity(identityCtx, r.state.Directory)
	cancel()
	if err != nil {
		return err
	}
	r.state.Version = info.Version
	if err = r.save(); err != nil {
		return err
	}
	// Refuse to start a second unmanaged daemon on the configured loopback API.
	healthCtx, cancel := context.WithTimeout(ctx, time.Second)
	_, healthErr := Health(healthCtx, r.Config)
	cancel()
	if healthErr == nil {
		return errors.New("stop the existing unmanaged Agent before enabling the updater")
	}
	r.child, err = Start(r.state.Directory, r.Working)
	if err != nil {
		return err
	}
	defer func() { r.child.Stop() }()
	if err = r.healthy(ctx, r.state.Version); err != nil {
		return err
	}
	if recovering {
		if err = r.phase(ctx, "ROLLED_BACK", 100, "RECOVERED_AFTER_RESTART"); err != nil {
			return err
		}
	}
	ticker := time.NewTicker(r.pollInterval())
	defer ticker.Stop()
	for {
		if r.state.Journal != nil && terminal(r.state.Journal.Phase) {
			j := r.state.Journal
			if err = r.panel.Report(ctx, j.Task.ID, j.Phase, j.Progress, j.ErrorCode); err == nil {
				r.state.Journal = nil
				if err = r.save(); err != nil {
					return err
				}
			}
		}
		poll, pollErr := r.poll(ctx)
		if pollErr == nil && poll.Task != nil && r.state.Journal == nil {
			if poll.Task.Status != "RUNNING" {
				return errors.New("update outcome requires operator recovery")
			}
			if err = r.execute(ctx, *poll.Task); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-r.child.done:
			return errors.New("managed Agent exited; restart supervisor after diagnosis")
		case <-ticker.C:
		}
	}
}
func terminal(phase string) bool {
	return phase == "COMPLETED" || phase == "ROLLED_BACK" || phase == "FAILED"
}

func (r *Runner) healthDeadline() time.Duration {
	if r.healthTimeout > 0 {
		return r.healthTimeout
	}
	return 90 * time.Second
}
func (r *Runner) pollInterval() time.Duration {
	if r.interval > 0 {
		return r.interval
	}
	return 10 * time.Second
}

func (r *Runner) healthProbeInterval() time.Duration {
	if r.interval > 0 {
		return r.interval
	}
	return 2 * time.Second
}
