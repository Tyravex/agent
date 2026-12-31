package workspacefs

import (
	"archive/zip"
	"github.com/Tyravex/agent/internal/software"
	"os"
	"path/filepath"
	"testing"
)

func TestQuiltIdentityUsesOfficialManifestAndModPolicy(t *testing.T) {
	directory := t.TempDir()
	file, err := os.Create(filepath.Join(directory, "server.jar"))
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	entry, _ := archive.Create("META-INF/MANIFEST.MF")
	entry.Write([]byte("Manifest-Version: 1.0\r\nMain-Class: org.quiltmc.loader.impl.launch.server.QuiltServerLauncher\r\n\r\n"))
	archive.Close()
	file.Close()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	identity, err := detectSoftware(root)
	if err != nil || identity["engine"] != "quilt" || minecraftExtensionEngine(root) != "quilt" || extensionKindForEngine("quilt") != "mod" {
		t.Fatal(identity, err)
	}
}
func TestQuiltCompanionRejectsChangedBinding(t *testing.T) {
	for _, body := range []string{software.QuiltLauncherConfiguration, "serverJar=../../outside.jar\n"} {
		directory := t.TempDir()
		stage := filepath.Join(directory, "stage")
		os.Mkdir(stage, 0755)
		os.WriteFile(filepath.Join(stage, software.QuiltLauncherProperties), []byte(body), 0644)
		root, err := os.OpenRoot(directory)
		if err != nil {
			t.Fatal(err)
		}
		err = publishQuiltCompanion(root, "stage")
		root.Close()
		if body == software.QuiltLauncherConfiguration && err != nil {
			t.Fatal(err)
		}
		if body != software.QuiltLauncherConfiguration && err == nil {
			t.Fatal("unsafe launcher binding published")
		}
	}
}
