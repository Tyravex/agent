package agentupdate

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSignedDownloadOverTLSAndTamperedPayload(t *testing.T) {
	for _, tampered := range []bool{false, true} {
		t.Run(map[bool]string{false: "valid", true: "tampered"}[tampered], func(t *testing.T) {
			public, private, _ := ed25519.GenerateKey(rand.Reader)
			der, _ := x509.MarshalPKIXPublicKey(public)
			key := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
			names, _ := FileNames("linux/amd64")
			bundle := Bundle{Platform: "linux/amd64"}
			files := map[string][]byte{}
			for _, name := range names {
				data := []byte("fixture-" + name)
				sum := sha256.Sum256(data)
				files[AssetName("1.2.3", "linux/amd64", name)] = data
				bundle.Files = append(bundle.Files, Artifact{Name: name, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))})
			}
			manifest, _ := json.Marshal(Manifest{Protocol: 1, Version: "1.2.3", Bundles: []Bundle{bundle}})
			files["agent-update.json"] = manifest
			files["agent-update.sig"] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(private, manifest)))
			if tampered {
				files[AssetName("1.2.3", "linux/amd64", names[1])] = []byte("changed")
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Node-Token") != "" || r.Header.Get("Authorization") != "" {
					t.Error("download leaked authentication")
				}
				data, ok := files[filepath.Base(r.URL.Path)]
				if !ok {
					w.WriteHeader(404)
					return
				}
				_, _ = w.Write(data)
			}))
			defer server.Close()
			root := t.TempDir()
			directory, err := downloadSigned(context.Background(), root, "1.2.3", "linux/amd64", key, func(string, int) {}, server.Client(), server.URL+"/")
			if tampered {
				if err == nil {
					t.Fatal("tampered helper was accepted")
				}
				entries, _ := os.ReadDir(root)
				if len(entries) != 0 {
					t.Fatal("partial release was retained")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range names {
				data, e := os.ReadFile(filepath.Join(directory, name))
				if e != nil || string(data) != "fixture-"+name {
					t.Fatal("wrong bundle content")
				}
			}
		})
	}
}
func TestDownloadRedirectsCannotForwardToAnArbitraryHost(t *testing.T) {
	request, _ := http.NewRequest("GET", "https://evil.example/asset", nil)
	if DownloadClient().CheckRedirect(request, []*http.Request{request}) == nil {
		t.Fatal("foreign host was accepted")
	}
	request, _ = http.NewRequest("GET", "http://github.com/Tyravex/agent", nil)
	if DownloadClient().CheckRedirect(request, []*http.Request{request}) == nil {
		t.Fatal("HTTP downgrade was accepted")
	}
}
