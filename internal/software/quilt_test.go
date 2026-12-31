package software

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func quiltStageFixture(t *testing.T, manifest string) *os.Root {
	t.Helper()
	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "libraries"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"server.jar": "official-game-fixture", "libraries/loader.jar": "loader-fixture"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	file, err := archive.Create("META-INF/MANIFEST.MF")
	if err != nil {
		t.Fatal(err)
	}
	file.Write([]byte(manifest))
	archive.Close()
	if err := os.WriteFile(filepath.Join(directory, "quilt-server-launch.jar"), buffer.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "libraries/loader.jar"), buffer.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

const validQuiltManifest = "Manifest-Version: 1.0\r\nMain-Class: org.quiltmc.loader.impl.launch.server.QuiltServerLauncher\r\nClass-Path: libraries/loader.jar\r\n\r\n"

func TestQuiltArtifactCoordinates(t *testing.T) {
	a := Artifact{Engine: "quilt", Version: "0.30.2", Loader: "0.30.2", Installer: "0.15.1", GameVersion: "1.21.8", URL: "https://maven.quiltmc.org/repository/release/org/quiltmc/quilt-installer/0.15.1/quilt-installer-0.15.1.jar", SHA256: "0a229138caa1b87fd8f5622038410696f98bb85871a279640e7002404c4d0dc2", Bytes: 8734533}
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Artifact){func(v *Artifact) { v.URL = "https://example.com/installer.jar" }, func(v *Artifact) { v.Installer = "0.15.2" }, func(v *Artifact) { v.Loader = "0.30.1" }, func(v *Artifact) { v.Version = "0.30.2-beta.1" }, func(v *Artifact) { v.Bytes = 33 * 1048576 }} {
		invalid := a
		mutate(&invalid)
		if invalid.Validate() == nil {
			t.Fatal("untrusted or mismatched Quilt artifact accepted")
		}
	}
}

func TestQuiltLauncherNormalization(t *testing.T) {
	root := quiltStageFixture(t, validQuiltManifest)
	if err := finalizeQuiltStage(root); err != nil {
		t.Fatal(err)
	}
	game, err := root.ReadFile(QuiltVanillaJar)
	if err != nil || string(game) != "official-game-fixture" {
		t.Fatal("game JAR was lost", err)
	}
	property, err := root.ReadFile(QuiltLauncherProperties)
	if err != nil || string(property) != QuiltLauncherConfiguration {
		t.Fatal("launcher binding", err)
	}
	file, err := root.Open("server.jar")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	info, _ := file.Stat()
	archive, err := zip.NewReader(file, info.Size())
	if err != nil || !IsQuiltLauncher(archive) {
		t.Fatal("normalized engine identity", err)
	}
}

func TestQuiltRejectsEscapingLauncherClasspath(t *testing.T) {
	for _, name := range []string{"../outside.jar", "https://example.com/evil.jar", "libraries/../outside.jar", "libraries/%2e%2e/outside.jar"} {
		t.Run(name, func(t *testing.T) {
			root := quiltStageFixture(t, "Main-Class: org.quiltmc.loader.impl.launch.server.QuiltServerLauncher\nClass-Path: "+name+"\n")
			if finalizeQuiltStage(root) == nil {
				t.Fatal("unsafe classpath accepted")
			}
		})
	}
}

func TestQuiltRejectsInterruptedLibraryDownloadsBeforePublication(t *testing.T) {
	root := quiltStageFixture(t, validQuiltManifest)
	file, err := root.OpenFile("libraries/loader.jar", os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		t.Fatal(err)
	}
	file.Write([]byte("PK\x03\x04partial-transfer"))
	file.Close()
	corrupt, err := quiltCorruptLibraries(root)
	if err != nil || len(corrupt) != 1 || corrupt[0] != "libraries/loader.jar" {
		t.Fatal(corrupt, err)
	}
	if finalizeQuiltStage(root) == nil {
		t.Fatal("partial library published")
	}
	raw, err := root.ReadFile("server.jar")
	if err != nil || string(raw) != "official-game-fixture" {
		t.Fatal("failed validation modified the base game")
	}
}
