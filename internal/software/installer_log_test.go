package software

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func installerLogFixture(t *testing.T) (*InstallerLog, string) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	log, err := NewInstallerLog(root)
	if err != nil {
		t.Fatal(err)
	}
	return log, filepath.Join(dir, "installer.log")
}
func TestInstallerLogPreservesSmallOutputAndClosesIdempotently(t *testing.T) {
	log, path := installerLogFixture(t)
	want := bytes.Repeat([]byte("normal compiler output\n"), 30000)
	for pos := 0; pos < len(want); {
		end := min(pos+7103, len(want))
		if n, e := log.Write(want[pos:end]); e != nil || n != end-pos {
			t.Fatal(n, e)
		}
		pos = end
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("ordinary output was changed", err)
	}
	if _, err := log.Write([]byte("late")); !errors.Is(err, os.ErrClosed) {
		t.Fatal("closed log accepted output")
	}
}
func TestInstallerLogRetainsFinalFailureAfterVerboseBuildOutput(t *testing.T) {
	log, path := installerLogFixture(t)
	prefix := []byte("BUILD START\n")
	log.Write(prefix)
	chunk := bytes.Repeat([]byte("verbose compiler message\n"), 10000)
	for i := 0; i < 12; i++ {
		if _, err := log.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	final := []byte("FINAL BUILD FAILURE: missing dependency\n")
	log.Write(final)
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || len(got) > 1048576 || !bytes.HasPrefix(got, prefix) || !bytes.HasSuffix(got, final) || bytes.Count(got, []byte("intermediate installer output omitted")) != 1 {
		t.Fatal("bounded failure context lost", len(got), err)
	}
}
func TestInstallerLogSerializesConcurrentWritersWithoutLosingFinalStatus(t *testing.T) {
	log, path := installerLogFixture(t)
	var group sync.WaitGroup
	for i := 0; i < 4; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < 800; j++ {
				if _, err := log.Write(bytes.Repeat([]byte("worker output\n"), 100)); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	group.Wait()
	final := []byte("BUILD FINISHED\n")
	log.Write(final)
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || len(got) > 1048576 || !bytes.HasSuffix(got, final) {
		t.Fatal("concurrent output lost final status", err)
	}
}
