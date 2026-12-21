package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupProviderConfiguration(t *testing.T) {
	directory := t.TempDir()
	binary := filepath.Join(directory, "restic-linux-amd64")
	if err := os.WriteFile(binary, []byte("synthetic binary metadata"), 0700); err != nil {
		t.Fatal(err)
	}
	base := `panel:
  url: "https://panel.example.test"
node:
  id: "node-test"
  token: "test-node-token"
api:
  token: "separate-test-api-token-at-least-32-characters"
`
	for _, row := range []struct {
		name, extra string
		valid       bool
	}{
		{"default", "", true},
		{"unknown", "backups:\n  provider: custom\n", false},
		{"missing binary", "backups:\n  provider: restic\n", false},
		{"relative binary", "backups:\n  restic_binary: ./restic\n", false},
		{"missing file", "backups:\n  restic_binary: /nonexistent/tyravex/restic\n", false},
		{"valid", fmt.Sprintf("backups:\n  provider: restic\n  restic_binary: '%s'\n", filepath.ToSlash(binary)), true},
	} {
		t.Run(row.name, func(t *testing.T) {
			file := filepath.Join(directory, strings.ReplaceAll(row.name, " ", "-")+".yml")
			if err := os.WriteFile(file, []byte(base+row.extra), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFile(file)
			if (err == nil) != row.valid {
				t.Fatalf("valid=%v error=%v", row.valid, err)
			}
			if row.name == "default" && cfg.BackupProvider != "archive" {
				t.Fatal("existing nodes changed default provider")
			}
		})
	}
}
