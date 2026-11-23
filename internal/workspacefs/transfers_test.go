package workspacefs

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func transferCall(t *testing.T, root, backups, op string, args Args) map[string]any {
	t.Helper()
	result, err := Run(root, backups, Request{Operation: op, Args: args, MaxBytes: 32 * 1024 * 1024})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func testRevision(t *testing.T, root, name string) string {
	t.Helper()
	info, err := os.Lstat(filepath.Join(root, "project", name))
	if err != nil {
		t.Fatal(err)
	}
	return revision(info)
}
func TestCopyTreeAndNoOverwrite(t *testing.T) {
	root, backups := fixture(t)
	project := filepath.Join(root, "project")
	if err := os.MkdirAll(filepath.Join(project, "src", "nested"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "src", "nested", "bot.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	args := Args{Path: "/src", Target: "/copy", ExpectedRevision: testRevision(t, root, "src")}
	transferCall(t, root, backups, "files.copy", args)
	data, err := os.ReadFile(filepath.Join(project, "copy", "nested", "bot.txt"))
	if err != nil || string(data) != "hello" {
		t.Fatal("copy contents missing", err)
	}
	if _, err = Run(root, backups, Request{Operation: "files.copy", Args: args}); err == nil {
		t.Fatal("existing destination overwritten")
	}
	args.Target = "/src/nested/copy"
	if _, err = Run(root, backups, Request{Operation: "files.copy", Args: args}); err == nil {
		t.Fatal("copied a folder into itself")
	}
	args.Target = "/stale"
	args.ExpectedRevision = "stale"
	if _, err = Run(root, backups, Request{Operation: "files.copy", Args: args}); err == nil {
		t.Fatal("stale revision accepted")
	}
}
func TestArchiveExtractRoundTrip(t *testing.T) {
	root, backups := fixture(t)
	project := filepath.Join(root, "project")
	_ = os.Mkdir(filepath.Join(project, "folder"), 0755)
	_ = os.WriteFile(filepath.Join(project, "folder", "a.txt"), []byte("first"), 0600)
	transferCall(t, root, backups, "files.archive", Args{Target: "/pack.zip", Entries: []FileReference{{Path: "/folder", ExpectedRevision: testRevision(t, root, "folder")}}})
	transferCall(t, root, backups, "files.extract", Args{Path: "/pack.zip", Target: "/unpacked", ExpectedRevision: testRevision(t, root, "pack.zip")})
	data, err := os.ReadFile(filepath.Join(project, "unpacked", "folder", "a.txt"))
	if err != nil || string(data) != "first" {
		t.Fatal("round trip failed", err)
	}
	if _, err = Run(root, backups, Request{Operation: "files.extract", Args: Args{Path: "/pack.zip", Target: "/unpacked", ExpectedRevision: testRevision(t, root, "pack.zip")}}); err == nil {
		t.Fatal("existing extraction destination overwritten")
	}
}
func testZip(t *testing.T, names []string, link bool) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range names {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if link {
			header.SetMode(os.ModeSymlink | 0777)
		}
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = file.Write([]byte("payload"))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
func TestExtractRejectsUnsafeArchives(t *testing.T) {
	cases := []struct {
		name string
		data []byte
	}{{"traversal", testZip(t, []string{"../outside"}, false)}, {"absolute", testZip(t, []string{"/outside"}, false)}, {"windows", testZip(t, []string{"C:/outside"}, false)}, {"symlink", testZip(t, []string{"link"}, true)}, {"duplicates", testZip(t, []string{"same", "SAME"}, false)}}
	huge := testZip(t, []string{"huge"}, false)
	offset := bytes.Index(huge, []byte{'P', 'K', 1, 2})
	if offset < 0 {
		t.Fatal("central header missing")
	}
	binary.LittleEndian.PutUint32(huge[offset+24:], uint32(maxTransferBytes+1))
	cases = append(cases, struct {
		name string
		data []byte
	}{"oversized", huge})
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			root, backups := fixture(t)
			project := filepath.Join(root, "project")
			if err := os.WriteFile(filepath.Join(project, "bad.zip"), item.data, 0600); err != nil {
				t.Fatal(err)
			}
			_, err := Run(root, backups, Request{Operation: "files.extract", Args: Args{Path: "/bad.zip", Target: "/result", ExpectedRevision: testRevision(t, root, "bad.zip")}, MaxBytes: 32 * 1024 * 1024})
			if err == nil {
				t.Fatal("unsafe archive accepted")
			}
			if _, err = os.Stat(filepath.Join(project, "result")); !os.IsNotExist(err) {
				t.Fatal("failed archive published")
			}
		})
	}
}
func TestCopyRefusesSymlinksAndDiskOverflow(t *testing.T) {
	root, backups := fixture(t)
	project := filepath.Join(root, "project")
	_ = os.Mkdir(filepath.Join(project, "source"), 0755)
	_ = os.WriteFile(filepath.Join(project, "source", "file"), []byte("payload"), 0600)
	args := Args{Path: "/source", Target: "/dest", ExpectedRevision: testRevision(t, root, "source")}
	if _, err := Run(root, backups, Request{Operation: "files.copy", Args: args, MaxBytes: 8}); err == nil {
		t.Fatal("disk budget ignored")
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(project, "source", "link")); err != nil {
		t.Skip("symlink creation unavailable")
	}
	args.ExpectedRevision = testRevision(t, root, "source")
	if _, err := Run(root, backups, Request{Operation: "files.copy", Args: args, MaxBytes: 32 * 1024 * 1024}); err == nil {
		t.Fatal("symlink followed during copy")
	}
}
func TestReadChunkSupportsLargerFilesAndPinsRevision(t *testing.T) {
	root, backups := fixture(t)
	file := filepath.Join(root, "project", "large.bin")
	data := bytes.Repeat([]byte{42}, 5*1024*1024)
	_ = os.WriteFile(file, data, 0600)
	first := transferCall(t, root, backups, "files.readChunk", Args{Path: "/large.bin"})
	decoded, err := base64.StdEncoding.DecodeString(first["contentBase64"].(string))
	if err != nil || len(decoded) != 4*1024*1024 || first["eof"] != false {
		t.Fatal("bad first chunk")
	}
	second := transferCall(t, root, backups, "files.readChunk", Args{Path: "/large.bin", Offset: int64(len(decoded)), ExpectedRevision: first["revision"].(string)})
	if second["eof"] != true {
		t.Fatal("missing end of file")
	}
	_ = os.WriteFile(file, []byte("changed"), 0600)
	if _, err = Run(root, backups, Request{Operation: "files.readChunk", Args: Args{Path: "/large.bin", ExpectedRevision: first["revision"].(string)}}); err == nil {
		t.Fatal("changed file read with stale revision")
	}
}
