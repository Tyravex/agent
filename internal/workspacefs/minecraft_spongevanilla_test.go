package workspacefs

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestSpongeIdentityPrecedesBundledForgeBootstrap(t *testing.T) {
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for _, name := range []string{"net/minecraftforge/bootstrap/Bootstrap.class", "org/spongepowered/vanilla/installer/InstallerMain.class"} {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write([]byte("fixture")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil || minecraftArchiveEngine(archive) != "spongevanilla" {
		t.Fatal("wrong engine", err)
	}
	if extensionKindForEngine("spongevanilla") != "" {
		t.Fatal("Bukkit installer exposed for SpongeAPI")
	}
}
