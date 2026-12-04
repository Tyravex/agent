package workspacefs

import (
	"encoding/base64"
	"errors"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func managedCall(t *testing.T, root, backups, op string, args Args) map[string]any {
	t.Helper()
	result, err := Run(root, backups, Request{Operation: op, Args: args, ManagedMinecraft: true, MaxBytes: 1048576, StartupMode: "java-jar"})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func networkFile(t *testing.T, root, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "project", "server.properties"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func assertManagedNetwork(t *testing.T, root string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "project", "server.properties"))
	if err != nil {
		t.Fatal(err)
	}
	values, err := mc.Parse(data)
	if err != nil || values["server-port"] != "25565" || values["server-ip"] != "" || values["rcon.port"] != "25575" || values["enable-query"] != "false" {
		t.Fatalf("network not normalized: %v", err)
	}
	return data
}
func TestMinecraftFileSaveNormalizesBeforeAtomicWriteAndReturnsActualContent(t *testing.T) {
	root, backups := fixture(t)
	secret := strings.Repeat("a", 64)
	networkFile(t, root, "server-port=25565\nenable-rcon=true\nrcon.password="+secret+"\n")
	current := call(t, root, backups, "files.read", Args{Path: "/server.properties"})
	args := Args{Path: "/server.properties", ExpectedHash: current["sha256"].(string), ContentBase64: base64.StdEncoding.EncodeToString([]byte("# User file\nserver-port=12345\nserver-\\u0070ort:12346\nserver-ip=192.0.2.1\nmotd=Hello\nrcon.password=replace\nenable-rcon=false\n"))}
	result := managedCall(t, root, backups, "files.write", args)
	actual := assertManagedNetwork(t, root)
	values, _ := mc.Parse(actual)
	if values["motd"] != "Hello" || values["rcon.password"] != secret || values["enable-rcon"] != "true" {
		t.Fatal("lost user settings or changed managed controls")
	}
	if result["contentBase64"] != base64.StdEncoding.EncodeToString(actual) || result["sha256"] != mcHash(actual) {
		t.Fatal("returned uploaded content instead of saved content")
	}
	if _, err := Run(root, backups, Request{Operation: "files.write", Args: args, ManagedMinecraft: true}); !errors.Is(err, ErrConflict) {
		t.Fatal("stale write accepted", err)
	}
}
func TestMinecraftOnlyPolicyAndProtectedFileLifecycle(t *testing.T) {
	root, backups := fixture(t)
	content := "server-port=12345\n"
	call(t, root, backups, "files.write", Args{Path: "/server.properties", ContentBase64: base64.StdEncoding.EncodeToString([]byte(content))})
	data, _ := os.ReadFile(filepath.Join(root, "project", "server.properties"))
	if string(data) != content {
		t.Fatal("applied Minecraft policy to another service")
	}
	current := call(t, root, backups, "files.read", Args{Path: "/server.properties"})
	for _, op := range []string{"files.remove", "files.rename", "files.mkdir"} {
		_, err := Run(root, backups, Request{Operation: op, ManagedMinecraft: true, Args: Args{Path: "/server.properties", Target: "/old.properties", ExpectedRevision: current["revision"].(string)}})
		if err == nil || err.Error() != "MC_PROPERTY_MANAGED" {
			t.Fatal("allowed managed file removal", op, err)
		}
	}
}
func TestMinecraftCopyAndRenameNormalizeDestination(t *testing.T) {
	for _, op := range []string{"files.copy", "files.rename"} {
		t.Run(op, func(t *testing.T) {
			root, backups := fixture(t)
			call(t, root, backups, "files.write", Args{Path: "/replacement.properties", ContentBase64: base64.StdEncoding.EncodeToString([]byte("server-port=12345\nmotd=Replacement\n"))})
			current := call(t, root, backups, "files.read", Args{Path: "/replacement.properties"})
			managedCall(t, root, backups, op, Args{Path: "/replacement.properties", Target: "/server.properties", ExpectedRevision: current["revision"].(string)})
			assertManagedNetwork(t, root)
			_, err := os.Stat(filepath.Join(root, "project", "replacement.properties"))
			if op == "files.rename" && !os.IsNotExist(err) {
				t.Fatal("rename retained source")
			}
			if op == "files.copy" && err != nil {
				t.Fatal("copy removed source")
			}
		})
	}
}
func TestMinecraftRestoreNormalizesAndRejectsMalformedBackupBeforeDeletingFiles(t *testing.T) {
	for _, malformed := range []bool{false, true} {
		t.Run(map[bool]string{true: "malformed", false: "valid"}[malformed], func(t *testing.T) {
			root, backups := fixture(t)
			archived := "server-port=12345\nserver-ip=192.0.2.1\nmotd=Restored\n"
			if malformed {
				archived += "invalid=\\uXXXX\n"
			}
			networkFile(t, root, archived)
			entry := call(t, root, backups, "backup.create", Args{})["backup"].(Backup)
			networkFile(t, root, "server-port=25565\nmotd=Current\n")
			_, err := Run(root, backups, Request{Operation: "backup.restore", ManagedMinecraft: true, MaxBytes: 1048576, Args: Args{BackupID: entry.ID}})
			if malformed {
				if err == nil {
					t.Fatal("restored malformed backup")
				}
				data, _ := os.ReadFile(filepath.Join(root, "project", "server.properties"))
				if !strings.Contains(string(data), "motd=Current") {
					t.Fatal("deleted original before validation")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				values, _ := mc.Parse(assertManagedNetwork(t, root))
				if values["motd"] != "Restored" {
					t.Fatal("lost restored settings")
				}
			}
		})
	}
}
func TestMinecraftStartPreparationRepairsDriftAndMissingProperties(t *testing.T) {
	for _, missing := range []bool{true, false} {
		root, backups := fixture(t)
		for _, name := range []string{"server.jar", "eula.txt"} {
			if err := os.WriteFile(filepath.Join(root, "project", name), []byte("eula=true\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if !missing {
			networkFile(t, root, "server-port=12345\nserver-ip=192.0.2.1\n")
		}
		ready := managedCall(t, root, backups, "runtime.preflight", Args{})
		if len(ready["startBlockers"].([]string)) != 0 {
			t.Fatal("fixable networking blocked start")
		}
		if missing {
			if _, err := os.Stat(filepath.Join(root, "project", "server.properties")); !os.IsNotExist(err) {
				t.Fatal("read-only preflight wrote a file")
			}
		}
		ready = managedCall(t, root, backups, "minecraft.network.prepare", Args{})
		if len(ready["startBlockers"].([]string)) != 0 {
			t.Fatal("start preparation failed")
		}
		assertManagedNetwork(t, root)
	}
}

func TestMinecraftFullVolumeRestoreKeepsPrivateControlsAndMapsPublicPortSeparately(t *testing.T) {
	root, backups := fixture(t)
	networkFile(t, root, "server-port=25570\nserver-ip=192.0.2.10\nmotd=Archived\nenable-rcon=false\n")
	created, err := Run(root, backups, Request{Operation: "backup.create", FullVolume: true, MaxBytes: 1048576})
	if err != nil {
		t.Fatal(err)
	}
	entry := created["backup"].(Backup)
	secret := strings.Repeat("b", 64)
	networkFile(t, root, "server-port=25565\nenable-rcon=true\nrcon.password="+secret+"\nmotd=Current\n")
	_, err = Run(root, backups, Request{Operation: "backup.restore", FullVolume: true, ManagedMinecraft: true, MaxBytes: 1048576, Args: Args{BackupID: entry.ID}})
	if err != nil {
		t.Fatal(err)
	}
	values, _ := mc.Parse(assertManagedNetwork(t, root))
	if values["motd"] != "Archived" || values["enable-rcon"] != "true" || values["rcon.password"] != secret {
		t.Fatal("restore replaced current private controls or lost restored settings")
	}
}

func TestMalformedMinecraftReplacementDoesNotChangeEitherFile(t *testing.T) {
	root, backups := fixture(t)
	content := "server-port=12345\nmotd=\\uZZZZ\n"
	call(t, root, backups, "files.write", Args{Path: "/replacement.properties", ContentBase64: base64.StdEncoding.EncodeToString([]byte(content))})
	current := call(t, root, backups, "files.read", Args{Path: "/replacement.properties"})
	for _, op := range []string{"files.copy", "files.rename"} {
		_, err := Run(root, backups, Request{Operation: op, ManagedMinecraft: true, MaxBytes: 1048576, Args: Args{Path: "/replacement.properties", Target: "/server.properties", ExpectedRevision: current["revision"].(string)}})
		if err == nil {
			t.Fatal("accepted malformed replacement", op)
		}
		if _, err = os.Stat(filepath.Join(root, "project", "server.properties")); !os.IsNotExist(err) {
			t.Fatal("published invalid target", op)
		}
		data, _ := os.ReadFile(filepath.Join(root, "project", "replacement.properties"))
		if string(data) != content {
			t.Fatal("changed source on failed replacement")
		}
	}
}

func TestMinecraftCanRepairMalformedExistingProperties(t *testing.T) {
	root, backups := fixture(t)
	networkFile(t, root, "server-port=12345\ninvalid=\\uZZZZ\n")
	current := call(t, root, backups, "files.read", Args{Path: "/server.properties"})
	managedCall(t, root, backups, "files.write", Args{Path: "/server.properties", ExpectedHash: current["sha256"].(string), ContentBase64: base64.StdEncoding.EncodeToString([]byte("server-port=12345\nmotd=Repaired\n"))})
	values, err := mc.Parse(assertManagedNetwork(t, root))
	if err != nil || values["motd"] != "Repaired" || values["enable-rcon"] != "false" {
		t.Fatal("failed to repair configuration safely", err)
	}
}

func TestMinecraftPropertiesCannotBecomeAnExtractedDirectory(t *testing.T) {
	root, backups := fixture(t)
	call(t, root, backups, "files.write", Args{Path: "/archive.zip", ContentBase64: base64.StdEncoding.EncodeToString([]byte("fixture"))})
	_, err := Run(root, backups, Request{Operation: "files.extract", ManagedMinecraft: true, Args: Args{Path: "/archive.zip", Target: "/server.properties"}})
	if err == nil || err.Error() != "MC_PROPERTY_MANAGED" {
		t.Fatal("allowed an archive directory at the managed file path", err)
	}
}
