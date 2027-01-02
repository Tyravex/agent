package nzp

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinnedServerInputsReachBuildContext(t *testing.T) {
	root := t.TempDir()
	if err := WriteBuildContext(root); err != nil {
		t.Fatal(err)
	}
	identity, err := os.ReadFile(filepath.Join(root, "identity.json"))
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Map struct {
			Vendored struct {
				Path   string
				Bytes  int
				SHA256 string
			}
		}
		Quakec struct {
			Vendored       string
			Bytes          int
			SHA256         string
			VendoredSource string
			SourceBytes    int
			SourceSHA256   string
		}
	}
	if err := json.Unmarshal(identity, &data); err != nil {
		t.Fatal(err)
	}
	inputs := []struct {
		name string
		size int
		hash string
	}{
		{data.Map.Vendored.Path, data.Map.Vendored.Bytes, data.Map.Vendored.SHA256},
		{data.Quakec.Vendored, data.Quakec.Bytes, data.Quakec.SHA256},
		{data.Quakec.VendoredSource, data.Quakec.SourceBytes, data.Quakec.SourceSHA256},
	}
	for _, input := range inputs {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(input.name)))
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(raw)
		if len(raw) != input.size || hex.EncodeToString(hash[:]) != input.hash {
			t.Fatal("pinned input differs", input.name)
		}
		archive, err := zip.OpenReader(filepath.Join(root, filepath.FromSlash(input.name)))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range archive.File {
			suffix := strings.ToLower(filepath.Ext(entry.Name))
			for _, excluded := range []string{".at3", ".wav", ".mp3", ".ogg", ".flac", ".mid", ".midi"} {
				if suffix == excluded {
					t.Fatal("audio is not a server build input")
				}
			}
		}
		archive.Close()
	}
	if raw, err := os.ReadFile(filepath.Join(root, "vendor", "LICENSE.assets.md")); err != nil || len(raw) == 0 {
		t.Fatal("asset notice missing", err)
	}
}
