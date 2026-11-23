package installation

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"path/filepath"
	"strings"
)

func (m *Manager) importProjectFiles(ctx context.Context, payload protocol.ServiceInstallPayloadV2, bundle *protocol.ProjectFilesBundle) error {
	checked, err := protocol.ValidateProjectFilesBundle(bundle, payload.Project)
	if err != nil {
		return err
	}
	directory, err := os.MkdirTemp("", "tyravex-project-")
	if err != nil {
		return errors.New("project staging unavailable")
	}
	defer func() {
		absolute, _ := filepath.Abs(directory)
		base, _ := filepath.Abs(os.TempDir())
		if filepath.Dir(absolute) == filepath.Clean(base) && strings.HasPrefix(filepath.Base(absolute), "tyravex-project-") {
			_ = os.RemoveAll(absolute)
		}
	}()
	for _, file := range checked.Files {
		destination := filepath.Join(directory, filepath.FromSlash(file.Path))
		relative, err := filepath.Rel(directory, destination)
		if err != nil || strings.HasPrefix(relative, "..") || filepath.IsAbs(relative) {
			return errors.New("unsafe project staging path")
		}
		if err = os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
			return errors.New("project staging unavailable")
		}
		content, err := base64.StdEncoding.Strict().DecodeString(file.ContentBase64)
		if err != nil {
			return errors.New("invalid project encoding")
		}
		if err = os.WriteFile(destination, content, 0600); err != nil {
			return errors.New("project staging failed")
		}
	}
	_, err = m.helperWithFiles(ctx, payload, "files", m.scannerImage, "/bin/sh", directory, "-c", "mkdir -p /app/project && cp -R /tyravex-source/. /app/project/ && chown -R 1000:1000 /app/project")
	return err
}
