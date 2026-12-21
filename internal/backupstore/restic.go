// Package backupstore integrates an operator-provided Restic executable. Repository
// paths and credentials belong to the agent; service requests never supply them.
package backupstore

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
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

var snapshotID = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Repository struct{ Binary, Directory string }
type Snapshot struct {
	ID         string `json:"snapshot_id"`
	AddedBytes int64  `json:"data_added_packed"`
}

func ValidSnapshot(id string) bool { return snapshotID.MatchString(id) }

// Restic stdout can include progress JSON. Bound diagnostic output and never
// forward stderr, which may contain local paths or credential diagnostics.
type boundedOutput struct{ buffer bytes.Buffer }

func (b *boundedOutput) Bytes() []byte { return b.buffer.Bytes() }
func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.buffer.Len()+len(p) > 1024*1024 {
		return 0, errors.New("BACKUP_ENGINE_OUTPUT_LIMIT")
	}
	return b.buffer.Write(p)
}

func (r Repository) command(input io.Reader, output io.Writer, args ...string) error {
	if !filepath.IsAbs(r.Binary) || !filepath.IsAbs(r.Directory) {
		return errors.New("BACKUP_ENGINE_UNAVAILABLE")
	}
	info, err := os.Lstat(r.Binary)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("BACKUP_ENGINE_UNAVAILABLE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 420*time.Second)
	defer cancel()
	base := []string{"--repo", filepath.Join(r.Directory, "restic"), "--password-file", filepath.Join(r.Directory, "restic-password"), "--no-cache", "--retry-lock", "1s"}
	cmd := exec.CommandContext(ctx, r.Binary, append(base, args...)...)
	// Do not inherit RESTIC_* variables, proxy credentials, or the agent environment.
	cmd.Env = []string{"HOME=" + os.TempDir(), "TMPDIR=" + os.TempDir(), "GOMAXPROCS=2"}
	if os.PathSeparator == '\\' {
		cmd.Env = append(cmd.Env, "SystemRoot="+os.Getenv("SystemRoot"), "TEMP="+os.TempDir(), "TMP="+os.TempDir())
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, output, io.Discard
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return errors.New("BACKUP_ENGINE_TIMEOUT")
		}
		return errors.New("BACKUP_ENGINE_FAILED")
	}
	return nil
}

func (r Repository) Initialize() error {
	if info, err := os.Lstat(filepath.Join(r.Directory, "restic")); err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
		return errors.New("BACKUP_REPOSITORY_INVALID")
	}
	password := filepath.Join(r.Directory, "restic-password")
	config := filepath.Join(r.Directory, "restic", "config")
	if info, err := os.Lstat(password); err == nil {
		if !info.Mode().IsRegular() || info.Size() != 65 {
			return errors.New("BACKUP_REPOSITORY_INVALID")
		}
	} else if !os.IsNotExist(err) {
		return err
	} else {
		// Never regenerate credentials for an existing repository.
		if _, e := os.Lstat(filepath.Join(r.Directory, "restic")); !os.IsNotExist(e) {
			return errors.New("BACKUP_REPOSITORY_INVALID")
		}
		secret := make([]byte, 32)
		if _, err = rand.Read(secret); err != nil {
			return err
		}
		file, e := os.OpenFile(password, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, err = file.WriteString(hex.EncodeToString(secret) + "\n")
		if err == nil {
			err = file.Sync()
		}
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if info, err := os.Lstat(config); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("BACKUP_REPOSITORY_INVALID")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if info, err := os.Lstat(filepath.Join(r.Directory, "restic")); err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
		return errors.New("BACKUP_REPOSITORY_INVALID")
	}
	return r.command(nil, &boundedOutput{}, "init", "--repository-version", "2")
}

func (r Repository) Put(input io.Reader, tag string) (Snapshot, error) {
	var result Snapshot
	if strings.ContainsAny(tag, "\x00\r\n") || len(tag) > 100 {
		return result, errors.New("BACKUP_METADATA_INVALID")
	}
	if err := r.Initialize(); err != nil {
		return result, err
	}
	output := &boundedOutput{}
	err := r.command(input, output, "backup", "--stdin", "--stdin-filename", "snapshot.tar", "--host", "tyravex", "--tag", tag, "--json")
	if err != nil {
		return result, err
	}
	for _, line := range bytes.Split(output.Bytes(), []byte("\n")) {
		var summary struct {
			MessageType string `json:"message_type"`
			Snapshot
		}
		if json.Unmarshal(line, &summary) == nil && summary.MessageType == "summary" {
			result = summary.Snapshot
		}
	}
	if !ValidSnapshot(result.ID) || result.AddedBytes < 0 {
		return result, errors.New("BACKUP_ENGINE_RESULT_INVALID")
	}
	return result, nil
}

func (r Repository) Dump(id string, output io.Writer) error {
	if !ValidSnapshot(id) {
		return errors.New("BACKUP_METADATA_INVALID")
	}
	return r.command(nil, output, "dump", id, "/snapshot.tar")
}
func (r Repository) Forget(id string) error {
	if !ValidSnapshot(id) {
		return errors.New("BACKUP_METADATA_INVALID")
	}
	return r.command(nil, &boundedOutput{}, "forget", id)
}
func (r Repository) Check() error { return r.command(nil, &boundedOutput{}, "check", "--read-data") }
func (r Repository) Prune() error {
	return r.command(nil, &boundedOutput{}, "prune", "--max-repack-size", "64M")
}

// Snapshots are used only to reclaim orphaned, Tyravex-tagged snapshots after an interrupted upload.
type StoredSnapshot struct {
	ID   string   `json:"id"`
	Tags []string `json:"tags"`
}

func (r Repository) Snapshots() ([]StoredSnapshot, error) {
	output := &boundedOutput{}
	if err := r.command(nil, output, "snapshots", "--json"); err != nil {
		return nil, err
	}
	var snapshots []StoredSnapshot
	if json.Unmarshal(output.Bytes(), &snapshots) != nil {
		return nil, errors.New("BACKUP_ENGINE_RESULT_INVALID")
	}
	for _, snapshot := range snapshots {
		if !ValidSnapshot(snapshot.ID) {
			return nil, errors.New("BACKUP_ENGINE_RESULT_INVALID")
		}
	}
	return snapshots, nil
}
