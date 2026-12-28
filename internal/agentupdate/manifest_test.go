package agentupdate

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func signed(t *testing.T, mutate func(*Manifest)) ([]byte, []byte, ed25519.PublicKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	names, _ := FileNames("linux/amd64")
	bundle := Bundle{Platform: "linux/amd64"}
	for _, name := range names {
		bundle.Files = append(bundle.Files, Artifact{Name: name, SHA256: strings.Repeat("a", 64), Size: 100})
	}
	manifest := Manifest{Protocol: 1, Version: "1.2.3", Bundles: []Bundle{bundle}}
	if mutate != nil {
		mutate(&manifest)
	}
	data, _ := json.Marshal(manifest)
	signature := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(private, data)))
	return data, signature, public
}
func TestManifestAuthenticityAndExactBundle(t *testing.T) {
	data, signature, public := signed(t, nil)
	if _, err := VerifyManifest(data, signature, public, "1.2.3", "linux/amd64"); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Manifest){func(m *Manifest) { m.Version = "1.2.4" }, func(m *Manifest) { m.Protocol = 2 }, func(m *Manifest) { m.Bundles[0].Files[0].Name = "../config.yml" }, func(m *Manifest) { m.Bundles[0].Files = m.Bundles[0].Files[:1] }, func(m *Manifest) { m.Bundles[0].Files[0].SHA256 = "bad" }, func(m *Manifest) { m.Bundles = append(m.Bundles, m.Bundles[0]) }, func(m *Manifest) { m.Bundles[0].Files[0].Size = 1 << 40 }} {
		data, sig, key := signed(t, change)
		if _, err := VerifyManifest(data, sig, key, "1.2.3", "linux/amd64"); err == nil {
			t.Fatal("unsafe manifest accepted")
		}
	}
	data[3] ^= 1
	if _, err := VerifyManifest(data, signature, public, "1.2.3", "linux/amd64"); err == nil {
		t.Fatal("tampering accepted")
	}
	_, _, other := signed(t, nil)
	if _, err := VerifyManifest(data, signature, other, "1.2.3", "linux/amd64"); err == nil {
		t.Fatal("wrong key accepted")
	}
}
func TestTrustedKeyAndJournalSafety(t *testing.T) {
	_, _, public := signed(t, nil)
	der, _ := x509.MarshalPKIXPublicKey(public)
	if _, err := PublicKey(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})); err != nil {
		t.Fatal(err)
	}
	if _, err := PublicKey([]byte("invalid")); err == nil {
		t.Fatal("invalid key accepted")
	}
	root := t.TempDir()
	initial := t.TempDir()
	state, err := ReadState(root, initial)
	if err != nil {
		t.Fatal(err)
	}
	state.Directory = filepath.Join(root, "..", "foreign")
	if err = WriteState(root, state); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadState(root, initial); err == nil {
		t.Fatal("escaped release directory accepted")
	}
	if err = SecureDirectory(initial); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if os.Symlink(initial, link) == nil {
		if SecureDirectory(link) == nil {
			t.Fatal("linked release root accepted")
		}
	}
}
func TestWorkerLockIsExclusiveAndReleased(t *testing.T) {
	root := t.TempDir()
	unlock, err := Lock(root)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := Lock(root); err == nil {
		other()
		t.Fatal("second worker acquired lock")
	}
	unlock()
	third, err := Lock(root)
	if err != nil {
		t.Fatal(err)
	}
	third()
}
