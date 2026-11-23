package protocol

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
)

func fileFixture() (ServiceGitProject, ProjectFilesBundle) {
	content := []byte("console.log(1)")
	sum := sha256.Sum256(content)
	file := ProjectFile{Path: "index.js", Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:]), ContentBase64: base64.StdEncoding.EncodeToString(content)}
	digest := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%s\n", file.Path, file.Size, file.SHA256)))
	source := ServiceGitProject{Kind: "files", BundleID: "12345678-1234-1234-1234-123456789abc", SHA256: hex.EncodeToString(digest[:]), FileCount: 1, TotalBytes: file.Size, Subdirectory: "."}
	return source, ProjectFilesBundle{BundleID: source.BundleID, SHA256: source.SHA256, Files: []ProjectFile{file}}
}
func TestFileBundleIntegrityAndPaths(t *testing.T) {
	source, bundle := fileFixture()
	raw, _ := json.Marshal(bundle)
	if _, err := DecodeProjectFiles(raw, source); err != nil {
		t.Fatal(err)
	}
	bundle.Files[0].ContentBase64 = base64.StdEncoding.EncodeToString([]byte("tampered"))
	raw, _ = json.Marshal(bundle)
	if _, err := DecodeProjectFiles(raw, source); err == nil {
		t.Fatal("accepted changed file content")
	}
	for _, path := range []string{"../token", "/etc/passwd", "C:/secret", "a\\b", ".git/config", "node_modules/a.js", "con.txt", "a./b"} {
		if ValidProjectFilePath(path) {
			t.Fatalf("accepted unsafe path %s", path)
		}
	}
	source.RepositoryURL = "https://github.com/example/bot.git"
	if ValidFilesDescriptor(source) {
		t.Fatal("accepted mixed Git/files source")
	}
}

func TestEmptyFileBundleIsBoundToEmptyDigest(t *testing.T) {
	digest := fmt.Sprintf("%x", sha256.Sum256(nil))
	descriptor := ServiceGitProject{Kind: "files", BundleID: "00000000-0000-0000-0000-000000000000", SHA256: digest, Subdirectory: "."}
	bundle := ProjectFilesBundle{BundleID: descriptor.BundleID, SHA256: digest, Files: []ProjectFile{}}
	if _, err := ValidateProjectFilesBundle(&bundle, descriptor); err != nil {
		t.Fatal(err)
	}
	descriptor.SHA256 = fmt.Sprintf("%064d", 0)
	bundle.SHA256 = descriptor.SHA256
	if _, err := ValidateProjectFilesBundle(&bundle, descriptor); err == nil {
		t.Fatal("accepted an unbound empty bundle")
	}
}
