package workspacefs

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestArclightIdentityPrecedesBundledLoaderMarkers(t *testing.T) {
	var body bytes.Buffer
	writer := zip.NewWriter(&body)
	for _, name := range []string{"io/izzel/arclight/server/Launcher.class", "net/neoforged/Marker.class", "net/fabricmc/Marker.class", "org/bukkit/Bukkit.class"} {
		if _, err := writer.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(body.Bytes()), int64(body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if minecraftArchiveEngine(archive) != "arclight" || extensionKindForEngine("arclight") != "" {
		t.Fatal("hybrid must not silently use standalone extension rules")
	}
}
