package workspacefs

import (
	"archive/zip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	mc "github.com/Tyravex/agent/internal/minecraft/tools"
)

const minecraftExtensionLedgerName = ".tyravex-extensions.json"

var extensionFilename = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,180}\.jar$`)
var extensionHash = regexp.MustCompile(`^[a-f0-9]{128}$`)
var extensionConfigPath = regexp.MustCompile(`^(config|defaultconfigs|kubejs|scripts)/[A-Za-z0-9_+./ -]+$`)

type minecraftExtensionHistory struct {
	Action     string   `json:"action,omitempty"`
	At         string   `json:"at"`
	ProjectIDs []string `json:"projectIds"`
	Filenames  []string `json:"filenames"`
}
type minecraftExtensionLedger struct {
	Installed []mc.ExtensionFile          `json:"installed"`
	History   []minecraftExtensionHistory `json:"history"`
}

func extensionPath(file mc.ExtensionFile) (string, error) {
	if file.Kind == "config" {
		name := file.Destination
		if len(name) > 240 || !extensionConfigPath.MatchString(name) || path.Clean(name) != name || path.Base(name) != file.Filename {
			return "", ErrPath
		}
		for _, part := range strings.Split(name, "/") {
			if part == "" || strings.HasPrefix(part, ".") {
				return "", ErrPath
			}
		}
		return name, nil
	}
	if !extensionFilename.MatchString(file.Filename) || (file.Kind != "plugin" && file.Kind != "mod") {
		return "", errors.New("MC_EXTENSION_ARTIFACT_INVALID")
	}
	directory := "plugins"
	if file.Kind == "mod" {
		directory = "mods"
	}
	name := path.Join(directory, file.Filename)
	if file.Destination != "" && file.Destination != name {
		return "", ErrPath
	}
	return name, nil
}
func readExtensionLedger(root *os.Root) (minecraftExtensionLedger, error) {
	ledger := minecraftExtensionLedger{Installed: []mc.ExtensionFile{}, History: []minecraftExtensionHistory{}}
	if _, err := root.Lstat(minecraftExtensionLedgerName); os.IsNotExist(err) {
		return ledger, nil
	}
	if err := check(root, minecraftExtensionLedgerName, false, false); err != nil {
		return ledger, err
	}
	file, err := root.Open(minecraftExtensionLedgerName)
	if err != nil {
		return ledger, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 1024*1024+1))
	if err != nil || len(data) > 1024*1024 || json.Unmarshal(data, &ledger) != nil || len(ledger.Installed) > 1000 || len(ledger.History) > 100 {
		return ledger, errors.New("MC_EXTENSION_LEDGER_INVALID")
	}
	for _, entry := range ledger.Installed {
		if _, err := installedExtensionPath(entry); err != nil {
			return ledger, err
		}
	}
	return ledger, nil
}
func minecraftExtensions(root *os.Root) (map[string]any, error) {
	ledger, err := readExtensionLedger(root)
	if err != nil {
		return nil, err
	}
	fingerprints := []string{}
	if info, e := root.Lstat("server.jar"); e == nil {
		if !info.Mode().IsRegular() {
			return nil, ErrPath
		}
		fingerprints = append(fingerprints, fmt.Sprintf("server.jar:%d:%d", info.Size(), info.ModTime().UnixNano()))
	}
	installed := []mc.ExtensionFile{}
	localFiles := []minecraftLocalExtension{}
	for _, directory := range []string{"plugins", "mods"} {
		if _, err := root.Lstat(directory); os.IsNotExist(err) {
			continue
		}
		if err := check(root, directory, false, false); err != nil {
			return nil, err
		}
		file, err := root.Open(directory)
		if err != nil {
			return nil, err
		}
		entries, err := file.ReadDir(4097)
		file.Close()
		if err != nil && err != io.EOF {
			return nil, err
		}
		if len(entries) > 4096 {
			return nil, errors.New("MC_SCAN_LIMIT")
		}
		for _, entry := range entries {
			if !extensionFilename.MatchString(strings.TrimSuffix(entry.Name(), ".disabled")) {
				continue
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return nil, ErrPath
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				return nil, ErrPath
			}
			fingerprints = append(fingerprints, fmt.Sprintf("%s/%s:%d:%d", directory, entry.Name(), info.Size(), info.ModTime().UnixNano()))
			kind := "plugin"
			if directory == "mods" {
				kind = "mod"
			}
			localFiles = append(localFiles, minecraftLocalExtension{Path: path.Join(directory, entry.Name()), Filename: entry.Name(), Kind: kind, Size: info.Size(), Enabled: !strings.HasSuffix(entry.Name(), ".disabled")})
		}
	}
	for _, entry := range ledger.Installed {
		name, _ := installedExtensionPath(entry)
		if check(root, name, false, false) == nil {
			installed = append(installed, entry)
			for index := range localFiles {
				if localFiles[index].Path == name {
					localFiles[index].Managed = true
					localFiles[index].ProjectID = entry.ProjectID
					localFiles[index].VersionID = entry.VersionID
				}
			}
			if entry.Kind == "config" {
				if info, e := root.Stat(name); e == nil {
					fingerprints = append(fingerprints, fmt.Sprintf("%s:%d:%d", name, info.Size(), info.ModTime().UnixNano()))
				}
			}
		}
	}
	sort.Strings(fingerprints)
	encoded, _ := json.Marshal(struct {
		Ledger       minecraftExtensionLedger
		Fingerprints []string
	}{ledger, fingerprints})
	engine := minecraftExtensionEngine(root)
	detection := "DETECTED"
	if engine == "custom" {
		detection = "UNKNOWN"
	}
	sort.Slice(localFiles, func(i, j int) bool { return localFiles[i].Path < localFiles[j].Path })
	return map[string]any{"revision": mcHash(encoded), "installed": installed, "history": ledger.History, "localFiles": localFiles, "detectedEngine": engine, "detection": detection}, nil
}

func downloadMinecraftExtension(ctx context.Context, root *os.Root, target string, entry mc.ExtensionFile) error {
	if entry.URL == "" {
		data, err := base64.StdEncoding.DecodeString(entry.ContentBase64)
		if err != nil || len(data) > 2*1024*1024 || int64(len(data)) != entry.Size || !extensionHash.MatchString(entry.SHA512) {
			return errors.New("MC_EXTENSION_ARTIFACT_INVALID")
		}
		digest := sha512.Sum512(data)
		if hex.EncodeToString(digest[:]) != entry.SHA512 {
			return errors.New("MC_EXTENSION_CHECKSUM_MISMATCH")
		}
		if entry.Kind != "config" {
			if _, err := zip.NewReader(strings.NewReader(string(data)), int64(len(data))); err != nil {
				return errors.New("MC_EXTENSION_ARTIFACT_INVALID")
			}
		}
		file, err := root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		defer file.Close()
		if _, err = file.Write(data); err != nil {
			return err
		}
		_ = file.Chown(1000, 1000)
		return file.Sync()
	}
	parsed, err := url.Parse(entry.URL)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "cdn.modrinth.com" || parsed.User != nil || !strings.HasPrefix(parsed.Path, "/data/") || !extensionHash.MatchString(entry.SHA512) || entry.Size < 1 || entry.Size > 256*1024*1024 {
		return errors.New("MC_EXTENSION_SOURCE_UNTRUSTED")
	}
	client := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("MC_EXTENSION_REDIRECT_DENIED") }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, entry.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Tyravex-Agent/1 (Minecraft extensions)")
	req.Header.Set("Accept-Encoding", "identity")
	response, err := client.Do(req)
	if err != nil {
		return errors.New("MC_EXTENSION_DOWNLOAD_FAILED")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return errors.New("MC_EXTENSION_DOWNLOAD_FAILED")
	}
	file, err := root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha512.New()
	size, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, entry.Size+1))
	if err != nil || size != entry.Size || hex.EncodeToString(hash.Sum(nil)) != entry.SHA512 {
		return errors.New("MC_EXTENSION_CHECKSUM_MISMATCH")
	}
	if entry.Kind != "config" {
		if _, err = zip.NewReader(file, size); err != nil {
			return errors.New("MC_EXTENSION_ARTIFACT_INVALID")
		}
	}
	if err = file.Sync(); err != nil {
		return err
	}
	_ = file.Chmod(0644)
	_ = file.Chown(1000, 1000)
	return nil
}

func applyMinecraftExtensions(root *os.Root, req Request, input mc.Input) (result map[string]any, err error) {
	snapshot, err := minecraftExtensions(root)
	if err != nil {
		return nil, err
	}
	if input.Revision == "" || input.Revision != snapshot["revision"] {
		return nil, ErrConflict
	}
	plan := input.ExtensionPlan
	if plan == nil {
		return nil, errors.New("MC_EXTENSION_PLAN_INVALID")
	}
	if extensionKindForEngine(plan.Engine) == "" || snapshot["detectedEngine"] != plan.Engine {
		return nil, errors.New("MC_EXTENSION_ENGINE_MISMATCH")
	}
	if plan.Action != "" && plan.Action != "INSTALL" {
		return manageMinecraftExtension(root, plan, snapshot)
	}
	if plan.Target != "" || len(plan.Files) < 1 || len(plan.Files) > 256 || len(plan.Remove) > 256 {
		return nil, errors.New("MC_EXTENSION_PLAN_INVALID")
	}
	ledger, err := readExtensionLedger(root)
	if err != nil {
		return nil, err
	}
	known := map[string]mc.ExtensionFile{}
	for _, entry := range ledger.Installed {
		name, _ := installedExtensionPath(entry)
		known[name] = entry
	}
	targets := map[string]bool{}
	replace := map[string]bool{}
	total := int64(0)
	inlineTotal := 0
	for _, entry := range plan.Files {
		name, err := installedExtensionPath(entry)
		if err != nil {
			return nil, err
		}
		compatible := entry.Kind == "plugin" && (plan.Engine == "paper" || plan.Engine == "spigot" || plan.Engine == "purpur" || plan.Engine == "velocity" || plan.Engine == "bungeecord") || (entry.Kind == "mod" || entry.Kind == "config") && (plan.Engine == "fabric" || plan.Engine == "forge" || plan.Engine == "neoforge" || plan.Engine == "quilt")
		if !compatible || targets[name] {
			return nil, errors.New("MC_EXTENSION_INCOMPATIBLE")
		}
		targets[name] = true
		if _, err := root.Lstat(name); !os.IsNotExist(err) {
			if err != nil {
				return nil, err
			}
			explicit := false
			for _, removal := range plan.Remove {
				explicit = explicit || removal == name
			}
			if previous, ok := known[name]; !ok || previous.ProjectID != entry.ProjectID && !explicit {
				return nil, errors.New("MC_EXTENSION_UNMANAGED_CONFLICT")
			}
			replace[name] = true
		}
		total += entry.Size
		inlineTotal += len(entry.ContentBase64)
	}
	if total < 1 || total > 1024*1024*1024 || inlineTotal > 2800000 {
		return nil, errors.New("MC_EXTENSION_ARTIFACT_INVALID")
	}
	for _, name := range plan.Remove {
		if _, ok := known[name]; !ok {
			return nil, errors.New("MC_EXTENSION_PLAN_INVALID")
		}
		replace[name] = true
	}
	if err = availableSpace(root, total, req.MaxBytes); err != nil {
		return nil, err
	}
	stage := ".tyravex-extension-" + randomID()
	if err = root.Mkdir(stage, 0700); err != nil {
		return nil, err
	}
	defer func() {
		if err == nil || err.Error() != "MC_OUTCOME_UNKNOWN" {
			_ = root.RemoveAll(stage)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	for index, entry := range plan.Files {
		if err = downloadMinecraftExtension(ctx, root, path.Join(stage, fmt.Sprintf("new-%d", index)), entry); err != nil {
			return nil, err
		}
	}
	// Recheck after network I/O; no files are replaced if the preview became stale.
	current, err := minecraftExtensions(root)
	if err != nil {
		return nil, err
	}
	if current["revision"] != input.Revision {
		return nil, ErrConflict
	}
	backups := map[string]string{}
	installed := []string{}
	committed := false
	defer func() {
		if committed {
			return
		}
		rollbackFailed := false
		for _, name := range installed {
			if e := root.Remove(name); e != nil && !os.IsNotExist(e) {
				rollbackFailed = true
			}
		}
		for name, backup := range backups {
			if e := root.Rename(backup, name); e != nil {
				rollbackFailed = true
			}
		}
		if rollbackFailed {
			err = errors.New("MC_OUTCOME_UNKNOWN")
		}
	}()
	for name := range replace {
		if check(root, name, false, false) != nil {
			return nil, ErrPath
		}
		backup := path.Join(stage, fmt.Sprintf("old-%d", len(backups)))
		if err = root.Rename(name, backup); err != nil {
			return nil, err
		}
		backups[name] = backup
	}
	for index, entry := range plan.Files {
		name, _ := installedExtensionPath(entry)
		directory := path.Dir(name)
		if err = extensionDirectories(root, directory); err != nil {
			return nil, err
		}
		if err = check(root, name, true, false); err != nil {
			return nil, err
		}
		if err = root.Rename(path.Join(stage, fmt.Sprintf("new-%d", index)), name); err != nil {
			return nil, err
		}
		installed = append(installed, name)
	}
	next := []mc.ExtensionFile{}
	for _, entry := range ledger.Installed {
		name, _ := installedExtensionPath(entry)
		if !replace[name] && !targets[name] {
			next = append(next, entry)
		}
	}
	at := time.Now().UTC().Format(time.RFC3339)
	projects := []string{}
	for _, entry := range plan.Files {
		entry.InstalledAt = at
		entry.ContentBase64 = ""
		next = append(next, entry)
		projects = append(projects, entry.ProjectID)
	}
	ledger.Installed = next
	ledger.History = append([]minecraftExtensionHistory{{At: at, ProjectIDs: projects, Filenames: installed}}, ledger.History...)
	if len(ledger.History) > 100 {
		ledger.History = ledger.History[:100]
	}
	encoded, err := json.Marshal(ledger)
	if err != nil {
		return nil, err
	}
	if err = mcAtomic(root, minecraftExtensionLedgerName, encoded); err != nil {
		return nil, err
	}
	committed = true
	return map[string]any{"installed": installed, "restartRequired": true}, nil
}

func extensionDirectories(root *os.Root, directory string) error {
	parts := strings.Split(directory, "/")
	for index := range parts {
		name := strings.Join(parts[:index+1], "/")
		if _, err := root.Lstat(name); os.IsNotExist(err) {
			if err = root.Mkdir(name, 0755); err != nil {
				return err
			}
			_ = root.Chown(name, 1000, 1000)
		}
		if err := check(root, name, false, false); err != nil {
			return err
		}
		info, err := root.Stat(name)
		if err != nil || !info.IsDir() {
			return ErrPath
		}
	}
	return nil
}
