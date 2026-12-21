package workspacefs

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupDownloadRejectsChangedArchive(t *testing.T) {
	root, backups := fixture(t)
	call(t, root, backups, "files.write", Args{Path: "/file.txt", ContentBase64: base64.StdEncoding.EncodeToString([]byte("original"))})
	entry := call(t, root, backups, "backup.create", Args{})["backup"].(Backup)
	file, err := os.OpenFile(filepath.Join(backups, backupArchiveName(entry)), os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt([]byte{0}, 0)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, err = Run(root, backups, Request{Operation: "backup.read", MaxBytes: 1048576, Args: Args{BackupID: entry.ID}})
	if err == nil || err.Error() != "BACKUP_CHECKSUM_MISMATCH" {
		t.Fatalf("corrupt backup was downloadable: %v", err)
	}
}

func TestInterruptedBackupDeletionIsVisibleAndResumable(t *testing.T) {
	root, backups := fixture(t)
	entry := call(t, root, backups, "backup.create", Args{})["backup"].(Backup)
	if err := os.WriteFile(filepath.Join(backups, entry.ID+".deleting"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	// Simulate termination after the archive disappeared but before metadata cleanup.
	if err := os.Remove(filepath.Join(backups, backupArchiveName(entry))); err != nil {
		t.Fatal(err)
	}
	listing := call(t, root, backups, "backup.list", Args{})["backups"].([]Backup)
	raw, _ := json.Marshal(listing[0])
	var metadata map[string]any
	_ = json.Unmarshal(raw, &metadata)
	if metadata["pendingDeletion"] != true {
		t.Fatal("interrupted deletion is shown as a usable backup")
	}
	_, err := Run(root, backups, Request{Operation: "backup.restore", MaxBytes: 1048576, Args: Args{BackupID: entry.ID}})
	if err == nil || err.Error() != "BACKUP_DELETION_PENDING" {
		t.Fatalf("restore was not blocked explicitly: %v", err)
	}
	call(t, root, backups, "backup.remove", Args{BackupID: entry.ID})
	if len(call(t, root, backups, "backup.list", Args{})["backups"].([]Backup)) != 0 {
		t.Fatal("retry did not complete metadata deletion")
	}
}

func TestResticCachedExportAndInterruptedDeletion(t *testing.T) {
	binary := os.Getenv("TYRAVEX_TEST_RESTIC_BINARY")
	if binary == "" {
		t.Skip("Real Restic binary required")
	}
	root, backups := fixture(t)
	data := make([]byte, 6*1024*1024)
	for i := range data {
		data[i] = byte(i % 251)
	}
	if err := os.WriteFile(filepath.Join(root, "project", "data.bin"), data, 0600); err != nil {
		t.Fatal(err)
	}
	invoke := func(operation string, args Args) (map[string]any, error) {
		return Run(root, backups, Request{Operation: operation, Args: args, MaxBytes: 16 * 1024 * 1024, ResticBinary: binary})
	}
	created, err := invoke("backup.create", Args{BackupProvider: "restic"})
	if err != nil {
		t.Fatal(err)
	}
	entry := created["backup"].(Backup)
	if _, err = invoke("backup.read", Args{BackupID: entry.ID}); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(backups, backupArchiveName(entry)), os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt([]byte{0}, 0)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = invoke("backup.read", Args{BackupID: entry.ID}); err == nil || err.Error() != "BACKUP_CHECKSUM_MISMATCH" {
		t.Fatalf("corrupt cache accepted: %v", err)
	}
	// Simulate process exit after forgetting the snapshot but before metadata cleanup.
	if err = os.WriteFile(filepath.Join(backups, entry.ID+".deleting"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	backupRoot, err := os.OpenRoot(backups)
	if err != nil {
		t.Fatal(err)
	}
	defer backupRoot.Close()
	repository, err := resticRepository(backupRoot, Request{ResticBinary: binary})
	if err != nil {
		t.Fatal(err)
	}
	if err = repository.Forget(entry.SnapshotID); err != nil {
		t.Fatal(err)
	}
	if _, err = invoke("backup.remove", Args{BackupID: entry.ID}); err != nil {
		t.Fatal(err)
	}
	listing, err := invoke("backup.list", Args{})
	if err != nil || len(listing["backups"].([]Backup)) != 0 {
		t.Fatalf("interrupted deletion did not finish: %v", err)
	}
}
