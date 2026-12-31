package workspacefs

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"github.com/Tyravex/agent/internal/games/rustserver"
	"github.com/Tyravex/agent/internal/minecraft"
	mctools "github.com/Tyravex/agent/internal/minecraft/tools"
	"github.com/Tyravex/agent/internal/minecraftproxy"
	"github.com/Tyravex/agent/internal/software"
	"io"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
)

const MaxFileBytes = 8 * 1024 * 1024

var ErrPath = errors.New("INVALID_SERVICE_PATH")
var ErrConflict = errors.New("FILE_REVISION_CHANGED")

type Args struct {
	Transfer         *TransferInput    `json:"transfer,omitempty"`
	BackupProvider   string            `json:"backupProvider,omitempty"`
	Command          string            `json:"command,omitempty"`
	Tool             *mctools.Input    `json:"tool,omitempty"`
	Force            bool              `json:"force,omitempty"`
	PlanID           string            `json:"planId,omitempty"`
	Plan             *software.Plan    `json:"plan,omitempty"`
	Environment      map[string]string `json:"environment,omitempty"`
	Entries          []FileReference   `json:"entries,omitempty"`
	Path             string            `json:"path,omitempty"`
	Target           string            `json:"target,omitempty"`
	ExpectedHash     string            `json:"expectedHash,omitempty"`
	ExpectedRevision string            `json:"expectedRevision,omitempty"`
	ContentBase64    string            `json:"contentBase64,omitempty"`
	BackupID         string            `json:"backupId,omitempty"`
	Offset           int64             `json:"offset,omitempty"`
}
type Request struct {
	Transfer *TransferInput `json:"transfer,omitempty"`
	// These fields are supplied by the agent, not by workspace request arguments.
	ResticBinary          string                   `json:"resticBinary,omitempty"`
	BackupDefaultProvider string                   `json:"backupDefaultProvider,omitempty"`
	ProxySettings         *minecraftproxy.Settings `json:"proxySettings,omitempty"`
	ManagedProxy          bool                     `json:"managedProxy,omitempty"`
	ManagedMinecraft      bool                     `json:"managedMinecraft,omitempty"`
	MinecraftLive         bool                     `json:"minecraftLive,omitempty"`
	FullVolume            bool                     `json:"fullVolume,omitempty"`
	SkipSafetyBackup      bool                     `json:"skipSafetyBackup,omitempty"`
	SoftwareArtifact      *software.Artifact       `json:"softwareArtifact,omitempty"`
	StageID               string                   `json:"stageId,omitempty"`
	MinecraftArtifact     *minecraft.Artifact      `json:"minecraftArtifact,omitempty"`
	EULAAccepted          bool                     `json:"eulaAccepted,omitempty"`
	Operation             string                   `json:"operation"`
	Args                  Args                     `json:"args"`
	MaxBytes              int64                    `json:"maxBytes"`
	StartupMode           string                   `json:"startupMode"`
	Entrypoint            string                   `json:"entrypoint"`
	PackageManager        string                   `json:"packageManager"`
	ProjectDirectory      string                   `json:"projectDirectory"`
}
type Entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Bytes    int64  `json:"bytes"`
	Modified string `json:"modified"`
	Revision string `json:"revision"`
	Symlink  bool   `json:"symlink"`
}

func clean(value string) (string, error) {
	if value == "" {
		value = "/"
	}
	if len(value) > 512 || !strings.HasPrefix(value, "/") || strings.ContainsAny(value, "\\\x00\r\n") {
		return "", ErrPath
	}
	for _, part := range strings.Split(value, "/") {
		if part == ".." || part == "." {
			return "", ErrPath
		}
	}
	return strings.TrimPrefix(path.Clean(value), "/"), nil
}
func check(root *os.Root, name string, allowMissing bool, finalLink bool) error {
	if name == "" {
		return nil
	}
	parts := strings.Split(name, "/")
	for i := range parts {
		current := strings.Join(parts[:i+1], "/")
		info, err := root.Lstat(current)
		if os.IsNotExist(err) && allowMissing && i == len(parts)-1 {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 && !(finalLink && i == len(parts)-1) {
			return ErrPath
		}
	}
	return nil
}
func revision(info fs.FileInfo) string {
	return strconv.FormatInt(info.Size(), 10) + ":" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
}
func randomID() string {
	data := make([]byte, 16)
	_, _ = rand.Read(data)
	data[6] = (data[6] & 15) | 64
	data[8] = (data[8] & 63) | 128
	raw := hex.EncodeToString(data)
	return raw[:8] + "-" + raw[8:12] + "-" + raw[12:16] + "-" + raw[16:20] + "-" + raw[20:]
}
func fileHash(root *os.Root, name string) (string, error) {
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", ErrPath
	}
	sum := sha256.New()
	if _, err = io.Copy(sum, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
func Run(dataDirectory, backupDirectory string, req Request) (map[string]any, error) {
	data, err := os.OpenRoot(dataDirectory)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	if req.Operation == "rust.console" {
		return rustserver.Command(data, req.Args.Command)
	}
	if req.FullVolume {
		if !strings.HasPrefix(req.Operation, "backup.") {
			return nil, ErrPath
		}
		return runBackup(data, backupDirectory, req)
	}
	info, err := data.Lstat("project")
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrPath
	}
	root, err := data.OpenRoot("project")
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if req.ProjectDirectory != "" && req.ProjectDirectory != "." {
		sub, e := clean("/" + req.ProjectDirectory)
		if e != nil {
			return nil, e
		}
		if e = check(root, sub, false, false); e != nil {
			return nil, e
		}
		child, e := root.OpenRoot(sub)
		if e != nil {
			return nil, e
		}
		defer child.Close()
		root = child
	}

	if strings.HasPrefix(req.Operation, "backup.") {
		return runBackup(root, backupDirectory, req)
	}
	if req.Operation == "rust.wipe" {
		return runRustWipe(root, backupDirectory, req)
	}
	if req.Operation == "proxy.install" {
		return installMinecraftProxy(root, req)
	}
	if req.Operation == "proxy.configure" {
		if err := configureMinecraftProxy(root, req.ProxySettings); err != nil {
			return nil, err
		}
		return map[string]any{"configured": true}, nil
	}
	if req.ManagedProxy && strings.HasPrefix(req.Operation, "files.") && req.Operation != "files.read" && req.Operation != "files.readChunk" && req.Operation != "files.list" && req.Operation != "files.tree" {
		names := []string{req.Args.Path, req.Args.Target}
		for _, entry := range req.Args.Entries {
			names = append(names, entry.Path)
		}
		for _, name := range names {
			normalized, err := clean(name)
			if err != nil {
				return nil, err
			}
			if normalized == "velocity.toml" || normalized == "config.yml" || normalized == "forwarding.secret" {
				return nil, errors.New("PROXY_MANAGED_CONFIGURATION")
			}
		}
	}
	if strings.HasPrefix(req.Operation, "software.") {
		return runSoftware(root, data, req)
	}
	if req.Operation == "minecraft.network.prepare" {
		if !req.ManagedMinecraft {
			return nil, ErrPath
		}
		return prepareMinecraftNetwork(root)
	}
	if strings.HasPrefix(req.Operation, "minecraft.") && req.Operation != "minecraft.install" {
		return runMinecraftTools(root, req)
	}
	name, err := clean(req.Args.Path)
	if err != nil {
		return nil, err
	}
	if err = minecraftManagedPathError(req, name); err != nil {
		return nil, err
	}
	if err = check(root, name, req.Operation == "files.write" || req.Operation == "files.mkdir", req.Operation == "files.remove"); err != nil {
		return nil, err
	}
	if req.Operation == "minecraft.install" {
		if !req.EULAAccepted || req.MinecraftArtifact == nil {
			return nil, errors.New("MINECRAFT_EULA_REQUIRED")
		}
		if req.SoftwareArtifact != nil {
			// Reuse the same isolated staging path as managed software changes.
			id := make([]byte, 16)
			if _, err := rand.Read(id); err != nil {
				return nil, err
			}
			value := hex.EncodeToString(id)
			req.StageID = value[:8] + "-" + value[8:12] + "-" + value[12:16] + "-" + value[16:20] + "-" + value[20:]
			if _, err := softwareStage(root, req); err != nil {
				return nil, err
			}
			return softwarePublish(root, req)
		}
		if err := minecraft.Download(context.Background(), root, *req.MinecraftArtifact); err != nil {
			return nil, errors.New("MINECRAFT_DOWNLOAD_FAILED")
		}
		for name, data := range map[string]string{"eula.txt": "eula=true\n", "server.properties": "server-port=25565\nserver-ip=\nonline-mode=true\nenable-rcon=false\nenable-query=false\n"} {
			file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if err != nil {
				return nil, err
			}
			_, writeErr := file.WriteString(data)
			closeErr := file.Close()
			if writeErr != nil {
				return nil, writeErr
			}
			if closeErr != nil {
				return nil, closeErr
			}
		}
		for _, name := range []string{"server.jar", "eula.txt", "server.properties"} {
			if err := root.Chown(name, 1000, 1000); err != nil {
				return nil, err
			}
		}
		return map[string]any{"installed": true}, nil
	}
	switch req.Operation {
	case "files.copy":
		return runCopy(root, req, name)
	case "files.archive":
		return runArchive(root, req)
	case "files.extract":
		return runExtract(root, req, name)
	case "files.readChunk":
		return readChunk(root, req, name)
	case "files.tree":
		return listTree(root, name)
	case "files.list":
		directory, err := root.Open(nameOrDot(name))
		if err != nil {
			return nil, err
		}
		defer directory.Close()
		entries, err := directory.ReadDir(10001)
		if err != nil && err != io.EOF {
			return nil, err
		}
		if len(entries) > 10000 {
			return nil, errors.New("DIRECTORY_TOO_LARGE")
		}
		result := []Entry{}
		for _, entry := range entries {
			info, err := root.Lstat(path.Join(name, entry.Name()))
			if err != nil {
				continue
			}
			kind := "file"
			if info.IsDir() {
				kind = "folder"
			}
			result = append(result, Entry{Name: entry.Name(), Path: "/" + path.Join(name, entry.Name()), Kind: kind, Bytes: info.Size(), Modified: info.ModTime().UTC().Format(time.RFC3339), Revision: revision(info), Symlink: info.Mode()&os.ModeSymlink != 0})
		}
		return map[string]any{"entries": result}, nil
	case "files.read":
		if name == "" {
			return nil, ErrPath
		}
		file, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			return nil, ErrPath
		}
		if info.Size() > MaxFileBytes {
			return nil, errors.New("FILE_TOO_LARGE")
		}
		bytes, err := io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
		if err != nil || len(bytes) > MaxFileBytes {
			return nil, errors.New("FILE_TOO_LARGE")
		}
		sum := sha256.Sum256(bytes)
		return map[string]any{"contentBase64": base64.StdEncoding.EncodeToString(bytes), "sha256": hex.EncodeToString(sum[:]), "revision": revision(info)}, nil
	case "files.write":
		if name == "" {
			return nil, ErrPath
		}
		content, err := base64.StdEncoding.Strict().DecodeString(req.Args.ContentBase64)
		if err != nil || len(content) > MaxFileBytes {
			return nil, errors.New("FILE_TOO_LARGE")
		}
		content, err = normalizeMinecraftWrite(root, req, name, content)
		if err != nil {
			return nil, err
		}
		original, statErr := root.Lstat(name)
		if statErr == nil {
			hash, err := fileHash(root, name)
			if err != nil {
				return nil, err
			}
			if hash != req.Args.ExpectedHash {
				return nil, ErrConflict
			}
		} else if !os.IsNotExist(statErr) || req.Args.ExpectedHash != "" {
			return nil, ErrConflict
		}
		temporary := path.Join(path.Dir(name), ".tyravex-write-"+randomID())
		defer root.Remove(temporary)
		file, err := root.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		if statErr == nil {
			_ = file.Chmod(original.Mode().Perm())
		}
		_, err = file.Write(content)
		if err == nil {
			err = file.Sync()
		}
		_ = file.Chown(1000, 1000)
		closeErr := file.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		// Recheck the expected content immediately before the atomic replacement.
		if statErr == nil {
			hash, err := fileHash(root, name)
			if err != nil || hash != req.Args.ExpectedHash {
				return nil, ErrConflict
			}
		} else if _, err := root.Lstat(name); !os.IsNotExist(err) {
			return nil, ErrConflict
		}
		if err = root.Rename(temporary, name); err != nil {
			return nil, err
		}
		sum := sha256.Sum256(content)
		result := map[string]any{"sha256": hex.EncodeToString(sum[:])}
		if managedProperties(req, name) {
			result["contentBase64"] = base64.StdEncoding.EncodeToString(content)
			result["networkManaged"] = true
		}
		return result, nil
	case "files.mkdir":
		if name == "" {
			return nil, ErrPath
		}
		if err = root.Mkdir(name, 0755); err != nil {
			return nil, err
		}
		_ = root.Chown(name, 1000, 1000)
		return map[string]any{}, nil
	case "files.remove", "files.rename":
		if name == "" {
			return nil, ErrPath
		}
		info, err := root.Lstat(name)
		if err != nil {
			return nil, err
		}
		if req.Args.ExpectedRevision == "" || revision(info) != req.Args.ExpectedRevision {
			return nil, ErrConflict
		}
		if req.Operation == "files.remove" {
			err = root.RemoveAll(name)
		} else {
			target, e := clean(req.Args.Target)
			if e != nil || target == "" || strings.HasPrefix(target, name+"/") {
				return nil, ErrPath
			}
			if e = check(root, target, true, false); e != nil {
				return nil, e
			}
			if _, e = root.Lstat(target); !os.IsNotExist(e) {
				return nil, ErrConflict
			}
			if managedProperties(req, target) {
				return renameMinecraftProperties(root, req, name)
			}
			err = root.Rename(name, target)
		}
		return map[string]any{}, err
	case "runtime.preflight":
		return preflight(root, req), nil
	default:
		return nil, errors.New("UNSUPPORTED_WORKSPACE_OPERATION")
	}
}
func nameOrDot(name string) string {
	if name == "" {
		return "."
	}
	return name
}
func preflight(root *os.Root, req Request) map[string]any {
	blockers := []string{}
	if req.StartupMode == "steam-game" || req.StartupMode == "native-game" {
		code := "STEAM_GAME_BINARY_REQUIRED"
		if req.StartupMode == "native-game" {
			code = "NATIVE_GAME_BINARY_REQUIRED"
		}
		// Catalog entrypoints are project-relative; the filesystem boundary expects a rooted workspace path.
		name, err := clean("/" + strings.TrimPrefix(req.Entrypoint, "/"))
		if err != nil || name == "" || check(root, name, false, false) != nil {
			blockers = append(blockers, code)
		} else if info, err := root.Stat(name); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			blockers = append(blockers, code)
		}
		return map[string]any{"startBlockers": blockers}
	}
	if req.StartupMode == "hytale" || req.StartupMode == "7-days-to-die" {
		names, code := []string{"Server/HytaleServer.jar", "Assets.zip"}, "HYTALE_FILES_REQUIRED"
		if req.StartupMode == "7-days-to-die" {
			names, code = []string{"7DaysToDieServer.x86_64", "tyravex-serverconfig.xml"}, "SEVEN_DAYS_BINARY_REQUIRED"
		}
		for _, name := range names {
			info, err := root.Stat(name)
			if err != nil || check(root, name, false, false) != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				blockers = append(blockers, code)
				break
			}
		}
		return map[string]any{"startBlockers": blockers}
	}
	if req.StartupMode == "valheim" {
		info, err := root.Stat("valheim_server.x86_64")
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			blockers = append(blockers, "VALHEIM_BINARY_REQUIRED")
		}
		return map[string]any{"startBlockers": blockers}
	}
	if req.ManagedProxy {
		blockers := []string{}
		for _, name := range []string{"server.jar"} {
			if check(root, name, false, false) != nil {
				blockers = append(blockers, "PROXY_FILES_REQUIRED")
				break
			}
			info, err := root.Stat(name)
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				blockers = append(blockers, "PROXY_FILES_REQUIRED")
				break
			}
		}
		return map[string]any{"startBlockers": blockers}
	}
	if req.StartupMode == "java-jar" {
		return minecraftPreflight(root, req.ManagedMinecraft)
	}
	// Dependency installers can produce a configured entrypoint from a build script.
	if req.PackageManager == "npm" || req.PackageManager == "pnpm" {
		data, err := root.ReadFile("package.json")
		if err != nil {
			blockers = append(blockers, "PROJECT_PACKAGE_REQUIRED")
		} else {
			if len(data) > 65536 {
				blockers = append(blockers, "PROJECT_PACKAGE_INVALID")
			} else {
				blockers = packageBlockers(root, req, data)
			}
		}
		if req.PackageManager == "pnpm" {
			if _, err := root.Stat("pnpm-lock.yaml"); err != nil {
				blockers = append(blockers, "PROJECT_LOCKFILE_REQUIRED")
			}
		}
	} else {
		if _, err := root.Stat(req.Entrypoint); err != nil {
			blockers = append(blockers, "PROJECT_ENTRYPOINT_REQUIRED")
		}
	}
	return map[string]any{"startBlockers": blockers}
}
func genericError(err error) string {
	if errors.Is(err, ErrPath) {
		return "INVALID_SERVICE_PATH"
	}
	if errors.Is(err, ErrConflict) {
		return "FILE_REVISION_CHANGED"
	}
	if os.IsNotExist(err) {
		return "FILE_NOT_FOUND"
	}
	if os.IsExist(err) {
		return "FILE_ALREADY_EXISTS"
	}
	text := err.Error()
	for _, r := range text {
		if r < 'A' || r > 'Z' {
			if r != '_' {
				return "WORKSPACE_OPERATION_FAILED"
			}
		}
	}
	return text
}
func ErrorCode(err error) string { return genericError(err) }
