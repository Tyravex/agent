package backupstore

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
)

func testRepository(t *testing.T) Repository {
	t.Helper()
	binary := os.Getenv("TYRAVEX_TEST_RESTIC_BINARY")
	if binary == "" {
		t.Skip("Set TYRAVEX_TEST_RESTIC_BINARY for real Restic integration")
	}
	return Repository{Binary: binary, Directory: t.TempDir()}
}

func TestResticDeduplicatesAndKeepsReferencedDataAfterPrune(t *testing.T) {
	r := testRepository(t)
	data := make([]byte, 16*1024*1024)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	first, err := r.Put(bytes.NewReader(data), "tyravex-backup:first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.Put(bytes.NewReader(data), "tyravex-backup:second")
	if err != nil {
		t.Fatal(err)
	}
	if first.AddedBytes < 1024*1024 || second.AddedBytes >= first.AddedBytes/10 {
		t.Fatalf("identical backup was not deduplicated: first=%d second=%d", first.AddedBytes, second.AddedBytes)
	}
	var restored bytes.Buffer
	if err = r.Dump(second.ID, &restored); err != nil || !bytes.Equal(restored.Bytes(), data) {
		t.Fatalf("dump mismatch: %v", err)
	}
	if err = r.Forget(first.ID); err != nil {
		t.Fatal(err)
	}
	if err = r.Prune(); err != nil {
		t.Fatal(err)
	}
	if err = r.Check(); err != nil {
		t.Fatal(err)
	}
	restored.Reset()
	if err = r.Dump(second.ID, &restored); err != nil || !bytes.Equal(restored.Bytes(), data) {
		t.Fatalf("referenced chunks were removed: %v", err)
	}
	if err = os.Remove(filepath.Join(r.Directory, "restic-password")); err != nil {
		t.Fatal(err)
	}
	if err = r.Initialize(); err == nil {
		t.Fatal("existing repository credentials were regenerated")
	}
}

func TestRepositoryIsolationAndInvalidSnapshot(t *testing.T) {
	r := testRepository(t)
	other := testRepository(t)
	snapshot, err := r.Put(bytes.NewReader([]byte("service A")), "service-a")
	if err != nil {
		t.Fatal(err)
	}
	if err = other.Initialize(); err != nil {
		t.Fatal(err)
	}
	if err = other.Dump(snapshot.ID, &bytes.Buffer{}); err == nil {
		t.Fatal("a different service repository exposed a snapshot")
	}
	for _, id := range []string{"latest", "--help", "../snapshot", "abc", snapshot.ID + ":/"} {
		if err = r.Dump(id, &bytes.Buffer{}); err == nil {
			t.Fatalf("invalid snapshot %q accepted", id)
		}
	}
}

func TestStorageLockRejectsOverlapAndReleases(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	unlock, err := Lock(root)
	if err != nil {
		t.Fatal(err)
	}
	if other, e := Lock(root); e == nil {
		other()
		t.Fatal("overlapping helper acquired a storage lock")
	}
	unlock()
	again, err := Lock(root)
	if err != nil {
		t.Fatal(err)
	}
	again()
}
