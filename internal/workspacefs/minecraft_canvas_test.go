package workspacefs

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestCanvasIdentityPrecedesSharedPaperclipBootstrap(t *testing.T) {
	var body bytes.Buffer
	writer := zip.NewWriter(&body)
	for _, name := range []string{"io/papermc/paperclip/Main.class", "META-INF/libraries/io/canvasmc/canvas/canvas-api/26.3/canvas-api-26.3.jar"} {
		file, _ := writer.Create(name)
		file.Write([]byte("fixture"))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(body.Bytes()), int64(body.Len()))
	if err != nil || minecraftArchiveEngine(archive) != "canvas" {
		t.Fatal("Canvas misidentified", err)
	}
	if extensionKindForEngine("canvas") != "" {
		t.Fatal("unreviewed Paper plugin catalog exposed to Canvas")
	}
}
