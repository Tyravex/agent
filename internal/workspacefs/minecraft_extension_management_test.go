package workspacefs

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"os"
	"path/filepath"
	"testing"
)

func extensionFixture(t *testing.T, engine string) (string, string) {
	t.Helper()
	root, backups := minecraftFixture(t)
	marker := map[string]string{"fabric": "net/fabricmc/loader/Main.class", "paper": "io/papermc/paperclip/Main.class", "forge": "net/minecraftforge/Main.class", "neoforge": "net/neoforged/Main.class", "vanilla": "net/minecraft/bundler/Main.class"}[engine]
	if marker == "" {
		marker = "example/Custom.class"
	}
	var jar bytes.Buffer
	writer := zip.NewWriter(&jar)
	entry, _ := writer.Create(marker)
	_, _ = entry.Write([]byte("fixture"))
	_ = writer.Close()
	if err := os.WriteFile(filepath.Join(root, "project", "server.jar"), jar.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return root, backups
}
func TestExtensionEngineUsesJarInsteadOfFolders(t *testing.T) {
	for _, engine := range []string{"vanilla", "paper", "fabric", "forge", "neoforge", "custom"} {
		t.Run(engine, func(t *testing.T) {
			root, backups := extensionFixture(t, engine)
			_ = os.Mkdir(filepath.Join(root, "project", "mods"), 0700)
			snapshot := minecraftCall(t, root, backups, "extensions.read", nil)
			if snapshot["detectedEngine"] != engine {
				t.Fatal(snapshot["detectedEngine"])
			}
			if engine == "custom" && snapshot["detection"] != "UNKNOWN" {
				t.Fatal("custom engine became trusted")
			}
			if engine == "vanilla" {
				_, err := Run(root, backups, Request{Operation: "minecraft.extensions.apply", Args: Args{Tool: &mc.Input{Revision: snapshot["revision"].(string), ExtensionPlan: &mc.ExtensionPlan{Engine: "fabric", Action: "REMOVE", Target: "mods/test.jar", Remove: []string{"mods/test.jar"}}}}})
				if err == nil || err.Error() != "MC_EXTENSION_ENGINE_MISMATCH" {
					t.Fatal("forged engine accepted", err)
				}
			}
		})
	}
}
func TestLocalExtensionDisableEnableRemoveAndHistory(t *testing.T) {
	root, backups := extensionFixture(t, "fabric")
	project := filepath.Join(root, "project")
	_ = os.Mkdir(filepath.Join(project, "mods"), 0700)
	contents := []byte("owned manual JAR bytes")
	if err := os.WriteFile(filepath.Join(project, "mods", "manual.jar"), contents, 0600); err != nil {
		t.Fatal(err)
	}
	view := minecraftCall(t, root, backups, "extensions.read", nil)
	inventory := view["localFiles"].([]minecraftLocalExtension)
	if len(inventory) != 1 || inventory[0].Managed || !inventory[0].Enabled {
		t.Fatal(inventory)
	}
	for _, action := range []string{"DISABLE", "ENABLE", "REMOVE"} {
		view = minecraftCall(t, root, backups, "extensions.read", nil)
		name := "mods/manual.jar"
		if action == "ENABLE" {
			name += ".disabled"
		}
		plan := &mc.ExtensionPlan{Engine: "fabric", Action: action, Target: name, Remove: []string{}}
		if action == "REMOVE" {
			plan.Remove = []string{name}
		}
		minecraftCall(t, root, backups, "extensions.apply", &mc.Input{Revision: view["revision"].(string), ExtensionPlan: plan})
		if action != "REMOVE" {
			target := "manual.jar"
			if action == "DISABLE" {
				target += ".disabled"
			}
			got, err := os.ReadFile(filepath.Join(project, "mods", target))
			if err != nil || !bytes.Equal(got, contents) {
				t.Fatal("bytes changed", err)
			}
		}
	}
	view = minecraftCall(t, root, backups, "extensions.read", nil)
	if len(view["localFiles"].([]minecraftLocalExtension)) != 0 || len(view["history"].([]minecraftExtensionHistory)) != 3 {
		t.Fatal("inventory/history mismatch")
	}
}
func TestExtensionManagementRejectsCollisionsStalePlansAndNonJarTargets(t *testing.T) {
	root, backups := extensionFixture(t, "paper")
	project := filepath.Join(root, "project")
	_ = os.Mkdir(filepath.Join(project, "plugins"), 0700)
	_ = os.WriteFile(filepath.Join(project, "plugins", "a.jar"), []byte("original"), 0600)
	view := minecraftCall(t, root, backups, "extensions.read", nil)
	_ = os.WriteFile(filepath.Join(project, "plugins", "a.jar.disabled"), []byte("do not overwrite"), 0600)
	call := func(revision, action, target string) error {
		plan := &mc.ExtensionPlan{Engine: "paper", Action: action, Target: target, Remove: []string{}}
		if action == "REMOVE" {
			plan.Remove = []string{target}
		}
		_, err := Run(root, backups, Request{Operation: "minecraft.extensions.apply", Args: Args{Tool: &mc.Input{Revision: revision, ExtensionPlan: plan}}})
		return err
	}
	if err := call(view["revision"].(string), "DISABLE", "plugins/a.jar"); err != ErrConflict {
		t.Fatal("stale plan accepted", err)
	}
	view = minecraftCall(t, root, backups, "extensions.read", nil)
	if err := call(view["revision"].(string), "DISABLE", "plugins/a.jar"); err == nil || err.Error() != "MC_EXTENSION_UNMANAGED_CONFLICT" {
		t.Fatal(err)
	}
	for _, target := range []string{"server.properties", "plugins/../server.jar", "mods/absent.jar", "plugins/a.jar/child"} {
		if call(view["revision"].(string), "REMOVE", target) == nil {
			t.Fatal("accepted unsafe target", target)
		}
	}
	got, _ := os.ReadFile(filepath.Join(project, "plugins", "a.jar"))
	if string(got) != "original" {
		t.Fatal("original changed")
	}
}

func TestManagedExtensionUpdatePreservesDisabledState(t *testing.T) {
	root, backups := extensionFixture(t, "fabric")
	contents, err := os.ReadFile(filepath.Join(root, "project", "server.jar"))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha512.Sum512(contents)
	file := mc.ExtensionFile{ProjectID: "project", VersionID: "v1", Filename: "first.jar", Kind: "mod", SHA512: hex.EncodeToString(digest[:]), Size: int64(len(contents)), ContentBase64: base64.StdEncoding.EncodeToString(contents)}
	snapshot := minecraftCall(t, root, backups, "extensions.read", nil)
	minecraftCall(t, root, backups, "extensions.apply", &mc.Input{Revision: snapshot["revision"].(string), ExtensionPlan: &mc.ExtensionPlan{Engine: "fabric", Files: []mc.ExtensionFile{file}}})
	snapshot = minecraftCall(t, root, backups, "extensions.read", nil)
	minecraftCall(t, root, backups, "extensions.apply", &mc.Input{Revision: snapshot["revision"].(string), ExtensionPlan: &mc.ExtensionPlan{Engine: "fabric", Action: "DISABLE", Target: "mods/first.jar"}})
	snapshot = minecraftCall(t, root, backups, "extensions.read", nil)
	installed := snapshot["installed"].([]mc.ExtensionFile)
	if len(installed) != 1 || installed[0].Enabled == nil || *installed[0].Enabled {
		t.Fatal("disabled ledger state missing")
	}
	no := false
	file.Enabled = &no
	file.VersionID = "v2"
	file.Filename = "second.jar"
	minecraftCall(t, root, backups, "extensions.apply", &mc.Input{Revision: snapshot["revision"].(string), ExtensionPlan: &mc.ExtensionPlan{Engine: "fabric", Files: []mc.ExtensionFile{file}, Remove: []string{"mods/first.jar.disabled"}}})
	if _, err = os.Stat(filepath.Join(root, "project", "mods", "second.jar")); !os.IsNotExist(err) {
		t.Fatal("disabled mod was enabled")
	}
	got, err := os.ReadFile(filepath.Join(root, "project", "mods", "second.jar.disabled"))
	if err != nil || !bytes.Equal(got, contents) {
		t.Fatal("update bytes missing", err)
	}
	snapshot = minecraftCall(t, root, backups, "extensions.read", nil)
	inventory := snapshot["localFiles"].([]minecraftLocalExtension)
	if len(inventory) != 1 || !inventory[0].Managed || inventory[0].Enabled || inventory[0].VersionID != "v2" {
		t.Fatal("updated metadata incorrect", inventory)
	}
}
