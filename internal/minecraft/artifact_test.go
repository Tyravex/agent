package minecraft

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"io"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func sample() Artifact {
	digest := sha1.Sum([]byte("jar"))
	hash := hex.EncodeToString(digest[:])
	return Artifact{Version: "1.21.4", URL: "https://piston-data.mojang.com/v1/objects/" + hash + "/server.jar", SHA1: hash, Bytes: 3, JavaMajor: 21}
}
func TestDownloadPublishesOnlyVerifiedArtifact(t *testing.T) {
	for _, body := range []string{"jar", "bad", "too long", ""} {
		t.Run(body, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: -1, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			err = download(context.Background(), root, sample(), client)
			_, exists := root.Stat("server.jar")
			if body == "jar" {
				if err != nil || exists != nil {
					t.Fatalf("valid download failed: %v", err)
				}
			} else if err == nil || !os.IsNotExist(exists) {
				t.Fatal("invalid artifact published")
			}
			directory, _ := root.Open(".")
			defer directory.Close()
			names, _ := directory.Readdirnames(-1)
			for _, name := range names {
				if strings.HasSuffix(name, ".tmp") {
					t.Fatal("temporary download leaked")
				}
			}
		})
	}
}
func TestDownloadPreservesExistingJar(t *testing.T) {
	root, _ := os.OpenRoot(t.TempDir())
	defer root.Close()
	file, _ := root.OpenFile("server.jar", os.O_CREATE|os.O_WRONLY, 0600)
	file.WriteString("original")
	file.Close()
	if download(context.Background(), root, sample(), nil) == nil {
		t.Fatal("existing JAR replaced")
	}
}
func TestArtifactRejectsUntrustedInputs(t *testing.T) {
	cases := []Artifact{sample(), sample(), sample(), sample()}
	cases[0].URL = "http://localhost/server.jar"
	cases[1].Bytes = maxArtifactBytes + 1
	cases[2].JavaMajor = 99
	cases[3].SHA1 = strings.Repeat("b", 40)
	for _, artifact := range cases {
		if artifact.Validate() == nil {
			t.Fatal("invalid artifact accepted")
		}
	}
}
func TestDownloadAddresses(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "100.64.0.1", "::1", "::ffff:127.0.0.1", "2001:db8::1"} {
		if publicAddress(netip.MustParseAddr(address)) {
			t.Fatalf("unsafe address accepted: %s", address)
		}
	}
	if !publicAddress(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("public address rejected")
	}
}
