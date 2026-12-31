package software

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

const QuiltVanillaJar = "libraries/tyravex/quilt/minecraft-server.jar"
const QuiltLauncherProperties = "quilt-server-launcher.properties"
const QuiltLauncherConfiguration = "serverJar=" + QuiltVanillaJar + "\n"

// The upstream installer can exit successfully after an interrupted library transfer.
// Verify ZIP structure and CRCs before publication; only corrupt regular library JARs may be retried.
func quiltCorruptLibraries(root *os.Root) ([]string, error) {
	invalid := errors.New("SOFTWARE_STAGE_INVALID")
	broken := []string{}
	count := 0
	err := fs.WalkDir(root.FS(), "libraries", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		count++
		if count > 20000 || entry.Type()&os.ModeSymlink != 0 {
			return invalid
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > 512*1048576 {
			return invalid
		}
		if !strings.HasSuffix(name, ".jar") {
			return nil
		}
		if !quiltJARComplete(root, name, info.Size()) {
			broken = append(broken, name)
		}
		return nil
	})
	return broken, err
}
func quiltJARComplete(root *os.Root, name string, size int64) bool {
	if size < 1 {
		return false
	}
	file, err := root.Open(name)
	if err != nil {
		return false
	}
	defer file.Close()
	archive, err := zip.NewReader(file, size)
	if err != nil || len(archive.File) > 20000 {
		return false
	}
	var total uint64
	for _, entry := range archive.File {
		total += entry.UncompressedSize64
		if entry.UncompressedSize64 > 128*1048576 || total > 512*1048576 {
			return false
		}
		reader, err := entry.Open()
		if err != nil {
			return false
		}
		n, err := io.Copy(io.Discard, io.LimitReader(reader, 128*1048576+1))
		reader.Close()
		if err != nil || uint64(n) != entry.UncompressedSize64 {
			return false
		}
	}
	return true
}

func quiltManifest(archive *zip.Reader) (map[string]string, bool) {
	if len(archive.File) > 128 {
		return nil, false
	}
	var manifest *zip.File
	for _, entry := range archive.File {
		if entry.Name == "META-INF/MANIFEST.MF" {
			if manifest != nil || entry.UncompressedSize64 > 65536 {
				return nil, false
			}
			manifest = entry
		}
	}
	if manifest == nil {
		return nil, false
	}
	reader, err := manifest.Open()
	if err != nil {
		return nil, false
	}
	defer reader.Close()
	body, err := io.ReadAll(io.LimitReader(reader, 65537))
	if err != nil || len(body) > 65536 {
		return nil, false
	}
	text := strings.ReplaceAll(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n ", "")
	values := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ": ")
		if !ok {
			return nil, false
		}
		if _, duplicate := values[key]; duplicate {
			return nil, false
		}
		values[key] = value
	}
	return values, values["Main-Class"] == "org.quiltmc.loader.impl.launch.server.QuiltServerLauncher"
}

// Quilt's official generated launcher contains a manifest instead of loader classes.
func IsQuiltLauncher(archive *zip.Reader) bool { _, ok := quiltManifest(archive); return ok }

// Normalize the official two-JAR installation without executing or copying upstream shell scripts.
// Keeping the game JAR under libraries lets the existing staged publication preserve both artifacts.
func finalizeQuiltStage(root *os.Root) error {
	invalid := errors.New("SOFTWARE_STAGE_INVALID")
	if corrupt, err := quiltCorruptLibraries(root); err != nil || len(corrupt) != 0 {
		return invalid
	}
	for _, name := range []string{"server.jar", "quilt-server-launch.jar"} {
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 512*1048576 {
			return invalid
		}
	}
	if err := fs.WalkDir(root.FS(), "libraries", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return invalid
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return root.Chmod(name, 0755)
		}
		if !info.Mode().IsRegular() || info.Size() > 512*1048576 {
			return invalid
		}
		return root.Chmod(name, 0644)
	}); err != nil {
		return invalid
	}
	file, err := root.Open("quilt-server-launch.jar")
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return err
	}
	archive, err := zip.NewReader(file, info.Size())
	if err != nil {
		file.Close()
		return invalid
	}
	manifest, ok := quiltManifest(archive)
	file.Close()
	if !ok {
		return invalid
	}
	classpath := strings.Fields(manifest["Class-Path"])
	if len(classpath) == 0 || len(classpath) > 128 {
		return invalid
	}
	for _, name := range classpath {
		if !strings.HasPrefix(name, "libraries/") || path.Clean(name) != name || strings.ContainsAny(name, ":\\\x00%") || !strings.HasSuffix(name, ".jar") {
			return invalid
		}
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() {
			return invalid
		}
	}
	if _, err := root.Lstat(QuiltLauncherProperties); !os.IsNotExist(err) {
		return invalid
	}
	if _, err := root.Lstat(QuiltVanillaJar); !os.IsNotExist(err) {
		return invalid
	}
	if err := root.MkdirAll(path.Dir(QuiltVanillaJar), 0755); err != nil {
		return err
	}
	if err := root.Rename("server.jar", QuiltVanillaJar); err != nil {
		return err
	}
	if err := root.Rename("quilt-server-launch.jar", "server.jar"); err != nil {
		return err
	}
	property, err := root.OpenFile(QuiltLauncherProperties, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = property.WriteString(QuiltLauncherConfiguration)
	// The generated binding contains no secret and must be readable by the runtime UID.
	if err == nil {
		err = property.Chmod(0644)
	}
	closeErr := property.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Chmod("server.jar", 0644)
}
