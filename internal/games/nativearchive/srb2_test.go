package nativearchive

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	srb2Runtime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/srb2"
	"github.com/Tyravex/agent/internal/games/nativeruntime"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

//go:embed test/srb2_test.py
var srb2BoundaryTests string

func TestSRB2PinnedSourceAndEnvironment(t *testing.T) {
	r, ok := Lookup("tyravex.srb2.server")
	if !ok || !r.Init || !r.Terminal || !r.ConsoleInput || r.StopCommand != "quit" || r.Artifact.Format != "embedded-source" || Capability(r) != "service.native-archive.srb2.v1" {
		t.Fatal("wrong compiled SRB2 contract")
	}
	for _, v := range []map[string]string{{"SERVER_NAME": "a\nquit"}, {"SERVER_NAME": "a\";quit"}, {"MAP_NAME": "../x"}, {"MAP_NAME": "map01;quit"}, {"MAX_PLAYERS": "33"}, {"PORT": "1234"}, {"LD_PRELOAD": "/tmp/x"}} {
		if _, e := r.Environment(v); e == nil {
			t.Fatal("unsafe values accepted")
		}
	}
	raw, e := srb2Runtime.BuildFiles.ReadFile("source.zip")
	if e != nil {
		t.Fatal(e)
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != r.Artifact.SHA256 || int64(len(raw)) != r.Artifact.Bytes {
		t.Fatal("embedded source drift")
	}
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil || len(z.File) != 447 {
		t.Fatal("invalid source archive")
	}
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "libs/") || strings.HasSuffix(f.Name, ".nsf") {
			t.Fatal("unexpected bundled upstream library or music")
		}
	}
}

func TestSRB2FilesystemBoundaries(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("descriptor-safe boundary requires Linux")
	}
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	installer := strings.Split(srb2Runtime.Installer, "\nif __name__==")[0]
	source := nativeruntime.BoundedFiles + "\n" + srb2Configuration + "\n" + installer + "\n" + srb2BoundaryTests
	if out, e := exec.Command(python, "-B", "-c", source).CombinedOutput(); e != nil {
		t.Fatalf("SRB2 boundary failed: %v %s", e, out)
	}
}

func TestSRB2SourceBuildContext(t *testing.T) {
	dir := t.TempDir()
	if e := srb2Runtime.WriteBuildContext(dir); e != nil {
		t.Fatal(e)
	}
	raw, e := srb2Runtime.BuildFiles.ReadFile("identity.json")
	var identity struct {
		SourceCommit string
		Assets       []struct{ Name string }
	}
	if e != nil || json.Unmarshal(raw, &identity) != nil || identity.SourceCommit != "8701ef41f617c06e23a7b8ccd2199c160c5d1dd1" || len(identity.Assets) != 6 {
		t.Fatal("source identity drift")
	}
	for _, v := range identity.Assets {
		if v.Name == "music.pk3" {
			t.Fatal("music must not be fetched")
		}
	}
}

//go:embed test/srb2_source_test.py
var srb2SourceTests string

func TestSRB2SourceDownloadBoundaries(t *testing.T) {
	name := "python3"
	// Avoid the Windows Store python3 alias; CI and local Windows use python.
	if runtime.GOOS == "windows" {
		name = "python"
	}
	python, err := exec.LookPath(name)
	if err != nil {
		t.Skip("Python is required for filtered source download tests")
	}
	raw, err := srb2Runtime.BuildFiles.ReadFile("source.py")
	if err != nil {
		t.Fatal(err)
	}
	builder, _ := json.Marshal(strings.Split(string(raw), "\nif __name__ ==")[0])
	generic, _ := json.Marshal(strings.Split(installScript, "\nclass BoundedReader:")[0])
	script := "builder_source = " + string(builder) + "\ngeneric_source = " + string(generic) + "\n" + srb2SourceTests
	if out, err := exec.Command(python, "-B", "-c", script).CombinedOutput(); err != nil {
		t.Fatalf("SRB2 filtered download boundary failed: %v %s", err, out)
	}
}
