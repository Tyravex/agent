package workspacefs

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
)

// TransferInput is delivered only through the dedicated, authenticated node migration channel.
// It is never accepted by the user-facing workspace command validator.
type TransferInput struct {
	CommandID     string            `json:"commandId,omitempty"`
	ID            string            `json:"id"`
	Action        string            `json:"action"`
	Scope         string            `json:"scope,omitempty"`
	Offset        int64             `json:"offset,omitempty"`
	ContentBase64 string            `json:"contentBase64,omitempty"`
	Backup        *Backup           `json:"backup,omitempty"`
	State         json.RawMessage   `json:"state,omitempty"`
	Environment   map[string]string `json:"environment,omitempty"`
	CopyBackups   bool              `json:"copyBackups,omitempty"`
}

const TransferMaxBytes int64 = 64 * 1024 * 1024 * 1024

// Archive creation and extraction deliberately reuse the backup path, link and size policies.
func RunTransfer(dataDirectory, backupDirectory, stagingDirectory string, input TransferInput, limit int64) (map[string]any, error) {
	if !backupID.MatchString(input.ID) || (input.Scope != "data" && input.Scope != "backups") || limit < 1 || limit > TransferMaxBytes {
		return nil, errors.New("TRANSFER_INVALID_REQUEST")
	}
	directory := dataDirectory
	if input.Scope == "backups" {
		directory = backupDirectory
	}
	source, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	stage, err := os.OpenRoot(stagingDirectory)
	if err != nil {
		return nil, err
	}
	defer stage.Close()
	descriptor := input.Scope + ".descriptor.json"
	if input.Action == "export" {
		if raw, err := stage.ReadFile(descriptor); err == nil {
			var entry Backup
			if json.Unmarshal(raw, &entry) != nil {
				return nil, errors.New("TRANSFER_METADATA_INVALID")
			}
			return map[string]any{"backup": entry}, verifyBackupChecksum(stage, entry)
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		entry, err := createScopedBackup(source, stage, limit, false, "volume")
		if err != nil {
			return nil, err
		}
		if entry.Skipped > 0 {
			return nil, errors.New("TRANSFER_UNSUPPORTED_FILES")
		}
		raw, _ := json.Marshal(entry)
		if err = stage.WriteFile(descriptor, raw, 0600); err != nil {
			return nil, err
		}
		return map[string]any{"backup": entry}, nil
	}
	if input.Backup == nil || !backupID.MatchString(input.Backup.ID) || input.Backup.Scope != "volume" || input.Backup.Provider != "" || input.Backup.PendingDeletion || input.Backup.Bytes < 1 || input.Backup.Bytes > limit+512*1024*1024 || len(input.Backup.SHA256) != 64 {
		return nil, errors.New("TRANSFER_METADATA_INVALID")
	}
	entry := *input.Backup
	name := backupArchiveName(entry)
	switch input.Action {
	case "read":
		file, err := stage.Open(name)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		if input.Offset < 0 || input.Offset >= entry.Bytes {
			return nil, errors.New("TRANSFER_OFFSET_INVALID")
		}
		if _, err = file.Seek(input.Offset, 0); err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(file, 4*1024*1024))
		if err != nil || len(data) == 0 {
			return nil, errors.New("TRANSFER_ARCHIVE_INCOMPLETE")
		}
		return map[string]any{"contentBase64": base64.StdEncoding.EncodeToString(data), "offset": input.Offset, "bytes": len(data)}, nil
	case "write":
		data, err := base64.StdEncoding.Strict().DecodeString(input.ContentBase64)
		if err != nil || len(data) == 0 || len(data) > 4*1024*1024 || input.Offset < 0 || input.Offset+int64(len(data)) > entry.Bytes {
			return nil, errors.New("TRANSFER_CHUNK_INVALID")
		}
		file, err := stage.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			return nil, errors.New("TRANSFER_ARCHIVE_INVALID")
		}
		// A repeated acknowledged chunk is harmless; conflicting or skipped bytes never overwrite data.
		if info.Size() > input.Offset {
			existing := make([]byte, len(data))
			n, err := file.ReadAt(existing, input.Offset)
			if err != nil || n != len(data) || string(existing) != string(data) {
				return nil, errors.New("TRANSFER_CHUNK_CONFLICT")
			}
		} else if info.Size() == input.Offset {
			if _, err = file.WriteAt(data, input.Offset); err != nil {
				return nil, err
			}
			if err = file.Sync(); err != nil {
				return nil, err
			}
		} else {
			return nil, errors.New("TRANSFER_OFFSET_INVALID")
		}
		return map[string]any{"offset": input.Offset + int64(len(data))}, nil
	case "verify":
		return map[string]any{"verified": true}, validateArchive(stage, entry, limit)
	case "restore":
		if _, err := stage.Stat(input.Scope + ".restored"); err == nil {
			return map[string]any{"restored": true}, nil
		}
		if _, err := restoreScopedBackup(source, stage, entry, limit, false); err != nil {
			return nil, err
		}
		if err := stage.WriteFile(input.Scope+".restored", nil, 0600); err != nil {
			return nil, err
		}
		return map[string]any{"restored": true}, nil
	}
	return nil, errors.New("TRANSFER_INVALID_REQUEST")
}
