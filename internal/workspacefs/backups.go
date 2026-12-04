package workspacefs

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

var backupID = regexp.MustCompile(`^[a-f0-9-]{36}$`)

type Backup struct {
	Scope     string `json:"scope,omitempty"`
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	Bytes     int64  `json:"bytes"`
	SHA256    string `json:"sha256"`
	Files     int    `json:"files"`
	Skipped   int    `json:"skipped"`
	Safety    bool   `json:"safety"`
}

func readBackup(root *os.Root, id string) (Backup, error) {
	var entry Backup
	if !backupID.MatchString(id) {
		return entry, ErrPath
	}
	data, err := root.ReadFile(id + ".json")
	if err != nil {
		return entry, err
	}
	if len(data) > 4096 || json.Unmarshal(data, &entry) != nil || entry.ID != id {
		return entry, errors.New("BACKUP_METADATA_INVALID")
	}
	return entry, nil
}
func backupList(root *os.Root) ([]Backup, error) {
	file, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	entries, err := file.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	result := []Backup{}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			item, err := readBackup(root, strings.TrimSuffix(entry.Name(), ".json"))
			if err == nil {
				result = append(result, item)
			}
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt > result[j].CreatedAt })
	return result, nil
}
func internalLink(name, target string) bool {
	if target == "" || strings.HasPrefix(target, "/") || strings.Contains(target, "\\") {
		return false
	}
	resolved := path.Clean(path.Join(path.Dir(name), target))
	return resolved != ".." && !strings.HasPrefix(resolved, "../")
}
func createBackup(project, backups *os.Root, limit int64, safety bool) (Backup, error) {
	return createScopedBackup(project, backups, limit, safety, "")
}
func createScopedBackup(project, backups *os.Root, limit int64, safety bool, scope string) (Backup, error) {
	result := Backup{ID: randomID(), CreatedAt: time.Now().UTC().Format(time.RFC3339), Safety: safety}
	result.Scope = scope
	items, err := backupList(backups)
	if err != nil {
		return result, err
	}
	if len(items) >= 5 {
		return result, errors.New("BACKUP_LIMIT_REACHED")
	}
	temporary := result.ID + ".tmp"
	file, err := backups.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return result, err
	}
	completed := false
	defer func() {
		file.Close()
		if !completed {
			_ = backups.Remove(temporary)
			_ = backups.Remove(result.ID + ".tar.gz")
			_ = backups.Remove(result.ID + ".json")
		}
	}()
	hash := sha256.New()
	compressed := gzip.NewWriter(io.MultiWriter(file, hash))
	archive := tar.NewWriter(compressed)
	var total int64
	err = fs.WalkDir(project.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if name == "." {
			return nil
		}
		info, err := project.Lstat(name)
		if err != nil {
			return err
		}
		link := ""
		if info.Mode()&os.ModeSymlink != 0 {
			link, err = project.Readlink(name)
			if err != nil || !internalLink(name, link) {
				result.Skipped++
				return nil
			}
		}
		if !info.Mode().IsRegular() && !info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			result.Skipped++
			return nil
		}
		header, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		header.Name = name
		header.Uid = 1000
		header.Gid = 1000
		header.Uname = ""
		header.Gname = ""
		if info.Mode().IsRegular() {
			total += info.Size()
			result.Files++
			if total > limit || result.Files > 200000 {
				return errors.New("BACKUP_TOO_LARGE")
			}
		}
		if err = archive.WriteHeader(header); err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			source, err := project.Open(name)
			if err != nil {
				return err
			}
			actual, err := source.Stat()
			if err != nil || !actual.Mode().IsRegular() {
				source.Close()
				return ErrPath
			}
			_, err = io.CopyN(archive, source, info.Size())
			source.Close()
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	if err = archive.Close(); err != nil {
		return result, err
	}
	if err = compressed.Close(); err != nil {
		return result, err
	}
	if err = file.Sync(); err != nil {
		return result, err
	}
	info, err := file.Stat()
	if err != nil {
		return result, err
	}
	result.Bytes = info.Size()
	result.SHA256 = hex.EncodeToString(hash.Sum(nil))
	if err = file.Close(); err != nil {
		return result, err
	}
	if err = backups.Rename(temporary, result.ID+".tar.gz"); err != nil {
		return result, err
	}
	metadata, _ := json.Marshal(result)
	if err = backups.WriteFile(result.ID+".json", metadata, 0600); err != nil {
		return result, err
	}
	completed = true
	return result, nil
}
func validateArchive(backups *os.Root, entry Backup, limit int64) error {
	file, err := backups.Open(entry.ID + ".tar.gz")
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != entry.SHA256 {
		return errors.New("BACKUP_CHECKSUM_MISMATCH")
	}
	if _, err = file.Seek(0, 0); err != nil {
		return err
	}
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer compressed.Close()
	archive := tar.NewReader(compressed)
	var total int64
	count := 0
	seen := map[string]bool{}
	for {
		header, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := header.Name
		if name == "" || strings.HasPrefix(name, "/") || path.Clean(name) != name || strings.HasPrefix(name, "../") || name == ".." || strings.Contains(name, "\\") || seen[name] {
			return ErrPath
		}
		seen[name] = true
		count++
		total += header.Size
		if total > limit || count > 200000 {
			return errors.New("BACKUP_TOO_LARGE")
		}
		if header.Typeflag != tar.TypeDir && header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeSymlink {
			return ErrPath
		}
		if header.Typeflag == tar.TypeSymlink && !internalLink(name, header.Linkname) {
			return ErrPath
		}
	}
	return nil
}
func restoreBackup(project, backups *os.Root, entry Backup, limit int64) (map[string]any, error) {
	return restoreScopedBackup(project, backups, entry, limit, true)
}
func restoreScopedBackup(project, backups *os.Root, entry Backup, limit int64, safetyRequired bool, policies ...*minecraftRestorePolicy) (map[string]any, error) {
	if err := validateArchive(backups, entry, limit); err != nil {
		return nil, err
	}
	var policy *minecraftRestorePolicy
	if len(policies) > 0 {
		policy = policies[0]
	}
	if err := policy.validate(backups, entry); err != nil {
		return nil, err
	}
	var safety Backup
	var err error
	if safetyRequired {
		safety, err = createScopedBackup(project, backups, limit, true, entry.Scope)
		if err != nil {
			return nil, err
		}
	}
	directory, err := project.Open(".")
	if err != nil {
		return nil, err
	}
	entries, err := directory.ReadDir(-1)
	directory.Close()
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if err = project.RemoveAll(entry.Name()); err != nil {
			return nil, errors.New("RESTORE_PARTIAL_SAFETY_BACKUP_AVAILABLE")
		}
	}
	file, err := backups.Open(entry.ID + ".tar.gz")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer compressed.Close()
	archive := tar.NewReader(compressed)
	type link struct{ name, target string }
	links := []link{}
	for {
		header, e := archive.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, errors.New("RESTORE_PARTIAL_SAFETY_BACKUP_AVAILABLE")
		}
		if header.Typeflag == tar.TypeSymlink {
			links = append(links, link{header.Name, header.Linkname})
			continue
		}
		if e = project.MkdirAll(path.Dir(header.Name), 0755); e != nil {
			return nil, e
		}
		if header.Typeflag == tar.TypeDir {
			e = project.MkdirAll(header.Name, 0755)
			_ = project.Chown(header.Name, 1000, 1000)
		} else {
			output, err := project.OpenFile(header.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, os.FileMode(header.Mode)&0777)
			if err != nil {
				return nil, err
			}
			_, e = io.CopyN(output, archive, header.Size)
			_ = output.Chown(1000, 1000)
			if e == nil {
				e = output.Sync()
			}
			output.Close()
		}
		if e != nil {
			return nil, errors.New("RESTORE_PARTIAL_SAFETY_BACKUP_AVAILABLE")
		}
	}
	for _, item := range links {
		if err = project.Symlink(item.target, item.name); err != nil {
			return nil, errors.New("RESTORE_PARTIAL_SAFETY_BACKUP_AVAILABLE")
		}
	}
	// Make auto-created parent directories writable for the runtime user.
	_ = fs.WalkDir(project.FS(), ".", func(name string, entry fs.DirEntry, _ error) error {
		if entry != nil && entry.IsDir() {
			_ = project.Chown(name, 1000, 1000)
		}
		return nil
	})
	if err := policy.apply(project); err != nil {
		return nil, errors.New("RESTORE_PARTIAL_SAFETY_BACKUP_AVAILABLE")
	}
	return map[string]any{"safetyBackup": safety}, nil
}
func runBackup(project *os.Root, directory string, req Request) (map[string]any, error) {
	backups, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer backups.Close()
	if req.MaxBytes < 1 {
		return nil, errors.New("INVALID_BACKUP_LIMIT")
	}
	switch req.Operation {
	case "backup.verify":
		entry, err := readBackup(backups, req.Args.BackupID)
		if err != nil {
			return nil, err
		}
		if entry.Skipped != 0 {
			return nil, errors.New("SOFTWARE_BACKUP_INCOMPLETE")
		}
		if (entry.Scope == "volume") != req.FullVolume {
			return nil, ErrPath
		}
		return map[string]any{"verified": true}, validateArchive(backups, entry, req.MaxBytes)
	case "backup.list":
		list, err := backupList(backups)
		return map[string]any{"backups": list, "limit": 5}, err
	case "backup.create":
		scope := ""
		if req.FullVolume {
			scope = "volume"
		}
		entry, err := createScopedBackup(project, backups, req.MaxBytes, false, scope)
		return map[string]any{"backup": entry}, err
	case "backup.read":
		entry, err := readBackup(backups, req.Args.BackupID)
		if err != nil {
			return nil, err
		}
		if req.Args.Offset < 0 || req.Args.Offset > entry.Bytes {
			return nil, ErrPath
		}
		file, err := backups.Open(entry.ID + ".tar.gz")
		if err != nil {
			return nil, err
		}
		defer file.Close()
		if _, err = file.Seek(req.Args.Offset, 0); err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(file, 4*1024*1024))
		if err != nil {
			return nil, err
		}
		return map[string]any{"contentBase64": base64.StdEncoding.EncodeToString(data), "eof": req.Args.Offset+int64(len(data)) >= entry.Bytes}, nil
	case "backup.remove":
		entry, err := readBackup(backups, req.Args.BackupID)
		if err != nil {
			return nil, err
		}
		if err = backups.Remove(entry.ID + ".tar.gz"); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		err = backups.Remove(entry.ID + ".json")
		return map[string]any{}, err
	case "backup.restore":
		entry, err := readBackup(backups, req.Args.BackupID)
		if err != nil {
			return nil, err
		}
		if (entry.Scope == "volume") != req.FullVolume {
			return nil, errors.New("SOFTWARE_BACKUP_SCOPE_MISMATCH")
		}
		if req.SkipSafetyBackup && !req.FullVolume {
			return nil, ErrPath
		}
		policy, err := newMinecraftRestorePolicy(project, req)
		if err != nil {
			return nil, err
		}
		return restoreScopedBackup(project, backups, entry, req.MaxBytes, !req.SkipSafetyBackup, policy)
	}
	return nil, errors.New("UNSUPPORTED_BACKUP_OPERATION")
}
