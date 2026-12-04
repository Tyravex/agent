package workspacefs

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestDetectSoftwareWithoutExecutingJar(t *testing.T) {
	for _, tc := range []struct{ entry, engine string }{{"io/papermc/paperclip/Main.class", "paper"}, {"net/fabricmc/loader/Main.class", "fabric"}, {"net/neoforged/Entry.class", "neoforge"}, {"org/spigotmc/Main.class", "spigot"}, {"unknown/Main.class", "custom"}} {
		t.Run(tc.engine, func(t *testing.T) {
			var buffer bytes.Buffer
			archive := zip.NewWriter(&buffer)
			file, _ := archive.Create(tc.entry)
			_, _ = file.Write([]byte("not executable"))
			_ = archive.Close()
			directory := t.TempDir()
			if err := os.WriteFile(filepath.Join(directory, "server.jar"), buffer.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(directory)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			result, err := detectSoftware(root)
			if err != nil || result["engine"] != tc.engine || len(result["sha1"].(string)) != 40 {
				t.Fatalf("incorrect detection: %#v %v", result, err)
			}
		})
	}
}
func TestSoftwarePublishRemovesPrivateStagingDirectory(t *testing.T) {
	directory := t.TempDir()
	id := "10000000-0000-0000-0000-000000000001"
	stage := filepath.Join(directory, ".tyravex-software", id)
	if err := os.MkdirAll(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "server.jar"), []byte("verified jar"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err = softwarePublish(root, Request{StageID: id}); err != nil {
		t.Fatal(err)
	}
	if _, err = root.Stat(".tyravex-software"); !os.IsNotExist(err) {
		t.Fatal("root-owned private staging directory would block runtime disk measurement")
	}
	if data, err := root.ReadFile("server.jar"); err != nil || string(data) != "verified jar" {
		t.Fatal("published artifact missing")
	}
}
func TestFullBackupIncludesDependenciesAndRootDataAndRequiresScopedRestore(t *testing.T) {
	directory, backups := t.TempDir(), t.TempDir()
	for name, content := range map[string]string{"project/world/level.dat": "world", "project/node_modules/package/index.js": "dependency", "venv/data": "outside-project"} {
		target := filepath.Join(directory, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, _ := os.OpenRoot(directory)
	defer root.Close()
	backupRoot, _ := os.OpenRoot(backups)
	defer backupRoot.Close()
	entry, err := createScopedBackup(root, backupRoot, 1048576, false, "volume")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Skipped != 0 || entry.Files < 3 {
		t.Fatalf("incomplete snapshot: %#v", entry)
	}
	if _, err = runBackup(root, backups, Request{Operation: "backup.restore", MaxBytes: 1048576, Args: Args{BackupID: entry.ID}}); err == nil {
		t.Fatal("full-volume restore accepted through ordinary project API")
	}
	if err = os.WriteFile(filepath.Join(directory, "project/world/level.dat"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = restoreScopedBackup(root, backupRoot, entry, 1048576, false); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"project/world/level.dat": "world", "project/node_modules/package/index.js": "dependency", "venv/data": "outside-project"} {
		data, err := os.ReadFile(filepath.Join(directory, filepath.FromSlash(name)))
		if err != nil || string(data) != content {
			t.Fatalf("snapshot did not restore %s: %v", name, err)
		}
	}
}
