package workspacefs

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	mc "github.com/Tyravex/agent/internal/minecraft/tools"
)

func TestSkyblockRealWorldArtifactAndVersionGuard(t *testing.T) {
	root, backups := minecraftFixture(t)
	project := filepath.Join(root, "project")
	var jar bytes.Buffer
	archive := zip.NewWriter(&jar)
	entry, _ := archive.Create("version.json")
	_, _ = entry.Write([]byte(`{"id":"1.21.1"}`))
	_ = archive.Close()
	if err := os.WriteFile(filepath.Join(project, "server.jar"), jar.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	view := minecraftCall(t, root, backups, "worlds.read", nil)
	minecraftCall(t, root, backups, "world.create", &mc.Input{Revision: view["revision"].(string), Name: "sky", Values: map[string]string{"template": "skyblock"}})
	data, err := os.ReadFile(filepath.Join(project, "sky", "level.dat"))
	if err != nil || len(data) < 3 || data[0] != 0x1f || data[1] != 0x8b {
		t.Fatal("not a real gzipped level.dat", err)
	}
	entries, err := os.ReadDir(filepath.Join(project, "sky", "region"))
	if err != nil || len(entries) != 4 {
		t.Fatal("region chunks missing", err)
	}
	if minecraftAtLeast1211("1.21") || minecraftAtLeast1211("1.20.6") || minecraftAtLeast1211("26.2-snapshot") || !minecraftAtLeast1211("26.2") {
		t.Fatal("unsafe template version match")
	}
}
func TestMinecraftGeneratorNamesRespectServerPropertyDialect(t *testing.T) {
	cases := []struct{ selected, existing, want string }{
		{"large_biomes", "minecraft:normal", "minecraft:large_biomes"},
		{"large_biomes", "DEFAULT", "LARGEBIOMES"},
		{"large_biomes", "default", "largeBiomes"},
		{"flat", "minecraft:normal", "minecraft:flat"},
	}
	for _, entry := range cases {
		got, err := minecraftGenerator(entry.selected, entry.existing)
		if err != nil || got != entry.want {
			t.Fatalf("got %s, want %s", got, entry.want)
		}
	}
}
func TestExtensionInlineInstallAndConfinement(t *testing.T) {
	root, backups := extensionFixture(t, "fabric")
	view := minecraftCall(t, root, backups, "extensions.read", nil)
	data := []byte("{\"enabled\":true}")
	digest := sha512.Sum512(data)
	file := mc.ExtensionFile{ProjectID: "pack", VersionID: "v1", Filename: "settings.json", Destination: "config/example/settings.json", Kind: "config", Size: int64(len(data)), SHA512: hex.EncodeToString(digest[:]), ContentBase64: base64.StdEncoding.EncodeToString(data)}
	plan := &mc.ExtensionPlan{Engine: "fabric", GameVersion: "1.21.1", Files: []mc.ExtensionFile{file}}
	minecraftCall(t, root, backups, "extensions.apply", &mc.Input{Revision: view["revision"].(string), ExtensionPlan: plan})
	actual, err := os.ReadFile(filepath.Join(root, "project", "config", "example", "settings.json"))
	if err != nil || !bytes.Equal(actual, data) {
		t.Fatal("override not installed", err)
	}
	view = minecraftCall(t, root, backups, "extensions.read", nil)
	if len(view["history"].([]minecraftExtensionHistory)) != 1 {
		t.Fatal("history missing")
	}
	for _, destination := range []string{"../outside", "server.properties", "config/../../server.properties", "config/.hidden"} {
		file.Destination = destination
		if _, err = extensionPath(file); err == nil {
			t.Fatalf("accepted %s", destination)
		}
	}
	if _, err = Run(root, backups, Request{Operation: "minecraft.extensions.apply", MinecraftLive: true, Args: Args{Tool: &mc.Input{Revision: view["revision"].(string), ExtensionPlan: plan}}}); err == nil || err.Error() != "MC_STOP_REQUIRED" {
		t.Fatal("live install accepted")
	}
}
func TestExtensionChecksumFailurePreservesExistingFiles(t *testing.T) {
	root, backups := extensionFixture(t, "fabric")
	view := minecraftCall(t, root, backups, "extensions.read", nil)
	file := mc.ExtensionFile{ProjectID: "pack", VersionID: "v1", Filename: "settings.json", Destination: "config/settings.json", Kind: "config", Size: 3, SHA512: hex.EncodeToString(make([]byte, 64)), ContentBase64: base64.StdEncoding.EncodeToString([]byte("new"))}
	_, err := Run(root, backups, Request{Operation: "minecraft.extensions.apply", MaxBytes: 16 * 1048576, Args: Args{Tool: &mc.Input{Revision: view["revision"].(string), ExtensionPlan: &mc.ExtensionPlan{Engine: "fabric", Files: []mc.ExtensionFile{file}}}}})
	if err == nil || err.Error() != "MC_EXTENSION_CHECKSUM_MISMATCH" {
		t.Fatal("bad checksum accepted", err)
	}
	if _, err = os.Stat(filepath.Join(root, "project", "config", "settings.json")); !os.IsNotExist(err) {
		t.Fatal("partial write exposed")
	}
}
