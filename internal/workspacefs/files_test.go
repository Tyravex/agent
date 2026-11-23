package workspacefs

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "project"), 0755); err != nil {
		t.Fatal(err)
	}
	return root, t.TempDir()
}
func call(t *testing.T, root, backups, op string, args Args) map[string]any {
	t.Helper()
	result, err := Run(root, backups, Request{Operation: op, Args: args, MaxBytes: 1048576})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func TestFileRevisionAndConfinement(t *testing.T) {
	root, backups := fixture(t)
	content := base64.StdEncoding.EncodeToString([]byte("hello"))
	call(t, root, backups, "files.write", Args{Path: "/bot.txt", ContentBase64: content})
	read := call(t, root, backups, "files.read", Args{Path: "/bot.txt"})
	hash := read["sha256"].(string)
	if _, err := Run(root, backups, Request{Operation: "files.write", Args: Args{Path: "/bot.txt", ContentBase64: content, ExpectedHash: "stale"}}); err != ErrConflict {
		t.Fatal("stale write accepted")
	}
	call(t, root, backups, "files.write", Args{Path: "/bot.txt", ContentBase64: base64.StdEncoding.EncodeToString([]byte("new")), ExpectedHash: hash})
	for _, name := range []string{"/../secret", "/a/../../secret", "/a\\secret", "/a/./secret"} {
		if _, err := Run(root, backups, Request{Operation: "files.read", Args: Args{Path: name}}); err == nil {
			t.Fatal("unsafe path accepted")
		}
	}
	current := call(t, root, backups, "files.read", Args{Path: "/bot.txt"})
	call(t, root, backups, "files.rename", Args{Path: "/bot.txt", Target: "/renamed.txt", ExpectedRevision: current["revision"].(string)})
	if _, err := os.Stat(filepath.Join(root, "project", "renamed.txt")); err != nil {
		t.Fatal(err)
	}
}
func TestSymlinksCannotExposeAnotherDirectory(t *testing.T) {
	root, backups := fixture(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "project", "escape")); err != nil {
		t.Skip("symbolic links unavailable")
	}
	if _, err := Run(root, backups, Request{Operation: "files.read", Args: Args{Path: "/escape/secret"}}); err == nil {
		t.Fatal("outside symlink followed")
	}
}
func TestBackupRestoreCreatesSafetyCopyAndVerifiesChecksum(t *testing.T) {
	root, backups := fixture(t)
	call(t, root, backups, "files.write", Args{Path: "/bot.txt", ContentBase64: base64.StdEncoding.EncodeToString([]byte("original"))})
	created := call(t, root, backups, "backup.create", Args{})
	entry := created["backup"].(Backup)
	read := call(t, root, backups, "files.read", Args{Path: "/bot.txt"})
	call(t, root, backups, "files.write", Args{Path: "/bot.txt", ExpectedHash: read["sha256"].(string), ContentBase64: base64.StdEncoding.EncodeToString([]byte("changed"))})
	restored := call(t, root, backups, "backup.restore", Args{BackupID: entry.ID})
	if !restored["safetyBackup"].(Backup).Safety {
		t.Fatal("missing safety backup")
	}
	data, err := os.ReadFile(filepath.Join(root, "project", "bot.txt"))
	if err != nil || string(data) != "original" {
		t.Fatal("file not restored")
	}
	if err = os.WriteFile(filepath.Join(backups, entry.ID+".tar.gz"), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Run(root, backups, Request{Operation: "backup.restore", Args: Args{BackupID: entry.ID}, MaxBytes: 1048576}); err == nil {
		t.Fatal("tampered backup restored")
	}
	data, _ = os.ReadFile(filepath.Join(root, "project", "bot.txt"))
	if string(data) != "original" {
		t.Fatal("invalid backup removed existing data")
	}
}
