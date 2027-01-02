package workspacefs

import (
	"crypto/sha256"
	"encoding/hex"
	"github.com/Tyravex/agent/internal/software"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func spongeForgeCompanionFixture(t *testing.T) (*os.Root, software.Artifact, string) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	body := []byte("known-core-mod-fixture")
	sum := sha256.Sum256(body)
	primary := software.Artifact{Engine: "spongeforge", Bytes: int64(len(body)), SHA256: hex.EncodeToString(sum[:])}
	stage := ".tyravex-software/11111111-2222-3333-4444-555555555555"
	if err := os.MkdirAll(filepath.Join(dir, stage, "mods"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, stage, software.SpongeForgeManagedMod), body, 0644); err != nil {
		t.Fatal(err)
	}
	return root, primary, stage
}
func TestSpongeForgePublishesOnlyKnownCoreAndRemovesItWhenLeavingEngine(t *testing.T) {
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		t.Skip("successful UID ownership publication is covered by the isolated Docker manager acceptance")
	}
	root, primary, stage := spongeForgeCompanionFixture(t)
	if err := publishKnownSpongeForgeCompanion(root, stage, primary, primary); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("mods/owner.jar", []byte("owner-data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := verifySpongeForgeFile(root, software.SpongeForgeManagedMod, primary); err != nil {
		t.Fatal(err)
	}
	if err := publishKnownSpongeForgeCompanion(root, stage, software.Artifact{Engine: "forge"}, primary); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Stat(software.SpongeForgeManagedMod); !os.IsNotExist(err) {
		t.Fatal("managed core remained", err)
	}
	if body, err := root.ReadFile("mods/owner.jar"); err != nil || string(body) != "owner-data" {
		t.Fatal("owner mod changed", err)
	}
}
func TestSpongeForgeNeverReplacesOrDeletesDifferentOwnerFile(t *testing.T) {
	for _, engine := range []string{"spongeforge", "forge"} {
		t.Run(engine, func(t *testing.T) {
			root, primary, stage := spongeForgeCompanionFixture(t)
			if err := root.Mkdir("mods", 0755); err != nil {
				t.Fatal(err)
			}
			if err := root.WriteFile(software.SpongeForgeManagedMod, []byte("owner-data"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := publishKnownSpongeForgeCompanion(root, stage, software.Artifact{Engine: engine}, primary); err == nil || err.Error() != "SOFTWARE_CONFIG_CHANGED" {
				t.Fatal(err)
			}
			if body, err := root.ReadFile(software.SpongeForgeManagedMod); err != nil || string(body) != "owner-data" {
				t.Fatal("owner data changed", err)
			}
		})
	}
}
func TestSpongeForgeRejectsChangedStagedCoreBeforePublication(t *testing.T) {
	root, primary, stage := spongeForgeCompanionFixture(t)
	if err := root.WriteFile(stage+"/"+software.SpongeForgeManagedMod, []byte("changed-core-fixture!!"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := publishKnownSpongeForgeCompanion(root, stage, primary, primary); err == nil {
		t.Fatal("changed core accepted")
	}
	if _, err := root.Stat(software.SpongeForgeManagedMod); !os.IsNotExist(err) {
		t.Fatal("invalid core published")
	}
}

func TestSpongeForgeRejectsSymbolicLinkCore(t *testing.T) {
	root, primary, stage := spongeForgeCompanionFixture(t)
	if err := root.Mkdir("mods", 0755); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("owner.bin", []byte("owner-data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := root.Symlink("../owner.bin", software.SpongeForgeManagedMod); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("Windows symlink privilege unavailable; Linux CI covers this guard")
		}
		t.Fatal(err)
	}
	if err := publishKnownSpongeForgeCompanion(root, stage, primary, primary); err == nil || err.Error() != "SOFTWARE_CONFIG_CHANGED" {
		t.Fatal("symlink accepted", err)
	}
	if body, err := root.ReadFile("owner.bin"); err != nil || string(body) != "owner-data" {
		t.Fatal("symlink target changed", err)
	}
}
