package workspacefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSoftwarePublishReplacesExistingJarAndPreservesConfiguration(t *testing.T) {
	directory := t.TempDir()
	id := "10000000-0000-0000-0000-000000000001"
	stage := filepath.Join(directory, ".tyravex-software", id)
	if err := os.MkdirAll(stage, 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"server.jar": "old jar", "server.properties": "motd=keep-me\n", ".tyravex-software/" + id + "/server.jar": "new jar"} {
		if err := os.WriteFile(filepath.Join(directory, filepath.FromSlash(name)), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err = softwarePublish(root, Request{StageID: id}); err != nil {
		t.Fatal(err)
	}
	for name, expected := range map[string]string{"server.jar": "new jar", "server.properties": "motd=keep-me\n"} {
		data, err := root.ReadFile(name)
		if err != nil || string(data) != expected {
			t.Fatalf("unexpected publication result for %s", name)
		}
	}
}

func TestSoftwarePublishMissingStagePreservesCurrentJar(t *testing.T) {
	directory := t.TempDir()
	original := []byte("current verified jar")
	if err := os.WriteFile(filepath.Join(directory, "server.jar"), original, 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	_, err = softwarePublish(root, Request{StageID: "10000000-0000-0000-0000-000000000001"})
	if err == nil || err.Error() != "SOFTWARE_STAGE_MISSING" {
		t.Fatal("missing stage was not diagnosed", err)
	}
	data, err := root.ReadFile("server.jar")
	if err != nil || string(data) != string(original) {
		t.Fatal("failed publication changed current JAR")
	}
}
func TestSoftwarePublishRejectsDirectoryTargetWithoutRemovingIt(t *testing.T) {
	directory := t.TempDir()
	id := "10000000-0000-0000-0000-000000000001"
	stage := filepath.Join(directory, ".tyravex-software", id)
	if err := os.MkdirAll(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "server.jar"), []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(directory, "server.jar"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err = softwarePublish(root, Request{StageID: id}); err != ErrPath {
		t.Fatal("non-file JAR target accepted", err)
	}
	if info, err := root.Stat("server.jar"); err != nil || !info.IsDir() {
		t.Fatal("publication removed original directory")
	}
	if _, err = root.Stat(filepath.Join(".tyravex-software", id, "server.jar")); err != nil {
		t.Fatal("rejected publication lost staged file")
	}
}
