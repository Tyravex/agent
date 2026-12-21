package workspacefs

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStoredBackupsRoundTripAndLegacyCompatibility(t *testing.T) {
	binary := os.Getenv("TYRAVEX_TEST_RESTIC_BINARY")
	if binary == "" {
		t.Skip("Real Restic binary required")
	}
	root, backups := fixture(t)
	data := make([]byte, 6*1024*1024)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(root, "project", "world.bin")
	if err := os.WriteFile(filename, data, 0600); err != nil {
		t.Fatal(err)
	}
	invoke := func(operation string, args Args) map[string]any {
		t.Helper()
		result, err := Run(root, backups, Request{Operation: operation, Args: args, MaxBytes: 32 * 1024 * 1024, ResticBinary: binary})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := invoke("backup.create", Args{BackupProvider: "restic"})["backup"].(Backup)
	second := invoke("backup.create", Args{BackupProvider: "restic"})["backup"].(Backup)
	legacy := invoke("backup.create", Args{BackupProvider: "archive"})["backup"].(Backup)
	if first.Format != "tar" || first.Provider != "restic" || second.AddedBytes >= first.AddedBytes/5 || legacy.Provider != "" {
		t.Fatal("provider metadata is incorrect")
	}
	if _, err := os.Stat(filepath.Join(backups, first.ID+".tar")); !os.IsNotExist(err) {
		t.Fatal("full staging archive retained after snapshot upload")
	}
	var downloaded []byte
	for offset := int64(0); ; {
		chunk := invoke("backup.read", Args{BackupID: first.ID, Offset: offset})
		part, err := base64.StdEncoding.DecodeString(chunk["contentBase64"].(string))
		if err != nil {
			t.Fatal(err)
		}
		downloaded = append(downloaded, part...)
		offset += int64(len(part))
		if chunk["eof"] == true {
			break
		}
	}
	digest := sha256.Sum256(downloaded)
	if int64(len(downloaded)) != first.Bytes || hex.EncodeToString(digest[:]) != first.SHA256 {
		t.Fatal("download does not match advertised archive checksum")
	}
	if _, err := os.Stat(filepath.Join(backups, first.ID+".export.tar")); !os.IsNotExist(err) {
		t.Fatal("download export was not cleaned")
	}
	if err := os.WriteFile(filename, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke("backup.restore", Args{BackupID: first.ID})
	restored, err := os.ReadFile(filename)
	if err != nil || !bytes.Equal(restored, data) {
		t.Fatal("deduplicated restore failed")
	}
	invoke("backup.verify", Args{BackupID: legacy.ID})
	invoke("backup.remove", Args{BackupID: first.ID})
	invoke("backup.prune", Args{})
	invoke("backup.verify", Args{BackupID: second.ID})
	listing := invoke("backup.list", Args{})
	storage := listing["storage"].(map[string]any)
	if storage["repositoryBytes"].(int64) <= 0 || storage["logicalBytes"].(int64) <= 0 {
		t.Fatal("missing storage accounting")
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(filepath.Join(backups, "restic-password"))
		if info.Mode().Perm()&0077 != 0 {
			t.Fatal("repository password is not private")
		}
	}
}

func TestResticUnavailableDoesNotSilentlyCreateArchive(t *testing.T) {
	root, backups := fixture(t)
	_, err := Run(root, backups, Request{Operation: "backup.create", Args: Args{BackupProvider: "restic"}, MaxBytes: 1024})
	if err == nil || err.Error() != "BACKUP_ENGINE_UNAVAILABLE" {
		t.Fatalf("unexpected error: %v", err)
	}
	entries, _ := os.ReadDir(backups)
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".json" {
			t.Fatal("failed snapshot appeared as a completed backup")
		}
	}
	_, err = Run(root, backups, Request{Operation: "backup.create", Args: Args{BackupProvider: "https://example.test/repo"}, MaxBytes: 1024})
	if err == nil || err.Error() != "BACKUP_PROVIDER_INVALID" {
		t.Fatal("unsupported provider accepted")
	}
}

func TestResticMinecraftRestoreKeepsAssignedNetwork(t *testing.T) {
	binary := os.Getenv("TYRAVEX_TEST_RESTIC_BINARY")
	if binary == "" {
		t.Skip("Real Restic binary required")
	}
	root, backups := fixture(t)
	networkFile(t, root, "server-port=12345\nserver-ip=192.0.2.1\nmotd=Archived\n")
	created, err := Run(root, backups, Request{Operation: "backup.create", MaxBytes: 1048576, ResticBinary: binary, Args: Args{BackupProvider: "restic"}})
	if err != nil {
		t.Fatal(err)
	}
	entry := created["backup"].(Backup)
	networkFile(t, root, "server-port=25565\nmotd=Current\n")
	_, err = Run(root, backups, Request{Operation: "backup.restore", ManagedMinecraft: true, MaxBytes: 1048576, ResticBinary: binary, Args: Args{BackupID: entry.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(assertManagedNetwork(t, root)), "motd=Archived") {
		t.Fatal("restored user configuration lost")
	}
}
