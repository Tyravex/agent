package workspacefs

import (
	"archive/tar"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestTransferArchiveRoundTripAndBackupVolume(t *testing.T) {
	sourceData, sourceBackups := fixture(t)
	targetData, targetBackups := fixture(t)
	exportStage, importStage := t.TempDir(), t.TempDir()
	data := make([]byte, 6*1024*1024)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceData, "project", "world.bin"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceBackups, "restic-password"), []byte("synthetic-test-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	id := "a1111111-1111-4111-8111-111111111111"
	invoke := func(root, backups, stage string, input TransferInput) map[string]any {
		t.Helper()
		value, err := RunTransfer(root, backups, stage, input, 16*1024*1024)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	for _, scope := range []string{"data", "backups"} {
		input := TransferInput{ID: id, Scope: scope, Action: "export"}
		first := invoke(sourceData, sourceBackups, exportStage, input)["backup"].(Backup)
		second := invoke(sourceData, sourceBackups, exportStage, input)["backup"].(Backup)
		if first.ID != second.ID {
			t.Fatal("export was not immutable")
		}
		input.Backup = &first
		for offset := int64(0); offset < first.Bytes; {
			input.Action = "read"
			input.Offset = offset
			chunk := invoke(sourceData, sourceBackups, exportStage, input)
			input.Action = "write"
			input.ContentBase64 = chunk["contentBase64"].(string)
			receipt := invoke(targetData, targetBackups, importStage, input)
			repeated := invoke(targetData, targetBackups, importStage, input)
			if repeated["offset"] != receipt["offset"] {
				t.Fatal("idempotent chunk changed")
			}
			input.ContentBase64 = base64.StdEncoding.EncodeToString([]byte("conflicting"))
			if _, err := RunTransfer(targetData, targetBackups, importStage, input, 16*1024*1024); err == nil {
				t.Fatal("conflicting chunk accepted")
			}
			offset = receipt["offset"].(int64)
		}
		input.Action = "verify"
		if invoke(targetData, targetBackups, importStage, input)["verified"] != true {
			t.Fatal("verification failed")
		}
		input.Action = "restore"
		invoke(targetData, targetBackups, importStage, input)
		invoke(targetData, targetBackups, importStage, input)
	}
	actual, err := os.ReadFile(filepath.Join(targetData, "project", "world.bin"))
	if err != nil || !bytes.Equal(actual, data) {
		t.Fatal("service data changed")
	}
	original, _ := os.ReadFile(filepath.Join(sourceData, "project", "world.bin"))
	if !bytes.Equal(original, data) {
		t.Fatal("source changed")
	}
	password, err := os.ReadFile(filepath.Join(targetBackups, "restic-password"))
	if err != nil || string(password) != "synthetic-test-secret" {
		t.Fatal("backup volume not preserved")
	}
}

func TestTransferRejectsTraversalAndCorruptArchives(t *testing.T) {
	for _, name := range []string{"../../escape", "/absolute", "project/file.txt"} {
		t.Run(name, func(t *testing.T) {
			root, backups := fixture(t)
			stage := t.TempDir()
			var archive bytes.Buffer
			writer := tar.NewWriter(&archive)
			if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: 3}); err != nil {
				t.Fatal(err)
			}
			_, _ = writer.Write([]byte("abc"))
			_ = writer.Close()
			digest := sha256.Sum256(archive.Bytes())
			entry := Backup{ID: "a1111111-1111-4111-8111-111111111111", Scope: "volume", Format: "tar", Bytes: int64(archive.Len()), SHA256: hex.EncodeToString(digest[:])}
			if name == "project/file.txt" {
				entry.SHA256 = string(bytes.Repeat([]byte("a"), 64))
			}
			input := TransferInput{ID: entry.ID, Scope: "data", Action: "write", Backup: &entry, ContentBase64: base64.StdEncoding.EncodeToString(archive.Bytes())}
			if _, err := RunTransfer(root, backups, stage, input, 1048576); err != nil {
				t.Fatal(err)
			}
			input.Action = "verify"
			if _, err := RunTransfer(root, backups, stage, input, 1048576); err == nil {
				t.Fatal("invalid archive verified")
			}
			input.Action = "restore"
			if _, err := RunTransfer(root, backups, stage, input, 1048576); err == nil {
				t.Fatal("invalid archive restored")
			}
			if _, err := os.Stat(filepath.Join(root, "project", "file.txt")); !os.IsNotExist(err) {
				t.Fatal("failed verification wrote a file")
			}
		})
	}
}
