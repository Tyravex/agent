package workspacefs

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestSpongeForgeIdentityPrecedesBundledForgeBootstrap(t *testing.T) {
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for _, name := range []string{"net/minecraftforge/bootstrap/Bootstrap.class", "org/spongepowered/forge/applaunch/transformation/ForgeTransformationService.class"} {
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
	if err != nil || minecraftArchiveEngine(archive) != "spongeforge" {
		t.Fatal("wrong engine", err)
	}
	if extensionKindForEngine("spongeforge") != "" {
		t.Fatal("Bukkit installer exposed for SpongeAPI")
	}
}
