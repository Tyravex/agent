package workspacefs

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestNeoForgeInstallerIdentityPrecedesLegacyForgePackages(t *testing.T) {
	directory := t.TempDir()
	file, err := os.Create(filepath.Join(directory, "server.jar"))
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	// Current NeoForge installers retain legacy Forge packages alongside NeoForge classes.
	for _, name := range []string{"net/minecraftforge/installer/Legacy.class", "net/neoforged/installer/Bootstrap.class"} {
		entry, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = entry.Write([]byte("fixture")); err != nil {
			t.Fatal(err)
		}
	}
	if err = archive.Close(); err != nil {
		t.Fatal(err)
	}
	file.Close()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	identity, err := detectSoftware(root)
	if err != nil {
		t.Fatal(err)
	}
	if identity["engine"] != "neoforge" || minecraftExtensionEngine(root) != "neoforge" {
		t.Fatal("inconsistent mixed-namespace engine identity", identity)
	}
}
