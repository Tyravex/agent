package workspacefs

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestFoliaIdentityPrecedesSharedPaperclipBootstrap(t *testing.T) {
	var body bytes.Buffer
	writer := zip.NewWriter(&body)
	for _, name := range []string{"io/papermc/paperclip/Main.class", "META-INF/libraries/dev/folia/folia-api/1.21.8/folia-api-1.21.8.jar"} {
		file, _ := writer.Create(name)
		file.Write([]byte("fixture"))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(body.Bytes()), int64(body.Len()))
	if err != nil || minecraftArchiveEngine(archive) != "folia" {
		t.Fatal("Folia misidentified", err)
	}
	if extensionKindForEngine("folia") != "" {
		t.Fatal("unreviewed Paper plugin catalog exposed to Folia")
	}
}
