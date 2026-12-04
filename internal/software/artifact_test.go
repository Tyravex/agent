package software

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"testing"
)

type responseTransport func(*http.Request) (*http.Response, error)

func (f responseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func paperArtifact(body string) Artifact {
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
	return Artifact{Engine: "paper", Version: "100", URL: "https://fill-data.papermc.io/v1/objects/" + hash + "/paper.jar", SHA256: hash, Bytes: int64(len(body))}
}
func TestArtifactTrustBoundary(t *testing.T) {
	valid := paperArtifact("jar")
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{"http://fill-data.papermc.io/a.jar", "https://localhost/a.jar", valid.URL + "?token=x", strings.Replace(valid.URL, "/paper.jar", "/../paper.jar", 1), strings.Replace(valid.URL, "/paper.jar", "/%2e%2e/paper.jar", 1), strings.Replace(valid.URL, "/paper.jar", "/folder/paper.jar", 1)} {
		a := valid
		a.URL = url
		if a.Validate() == nil {
			t.Errorf("accepted unsafe URL %q", url)
		}
	}
	for _, value := range []string{"127.0.0.1", "::1", "10.0.0.1", "169.254.169.254", "100.64.0.1", "192.0.2.10", "::ffff:192.168.1.1"} {
		if publicIP(netip.MustParseAddr(value)) {
			t.Errorf("accepted private/special IP %s", value)
		}
	}
	if !publicIP(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("rejected public IP")
	}
}
func TestDownloadVerifiesDigestAndRemovesPartialFile(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		ok         bool
	}{{"verified", "jar", 200, true}, {"digest mismatch", "bad", 200, false}, {"short body", "x", 200, false}, {"HTTP error", "jar", 404, false}} {
		t.Run(tc.name, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			client := &http.Client{Transport: responseTransport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Accept-Encoding") != "identity" {
					t.Fatal("compressed artifact permitted")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: http.Header{}, ContentLength: int64(len(tc.body))}, nil
			})}
			digest, err := download(context.Background(), root, paperArtifact("jar"), client)
			if tc.ok {
				if err != nil || len(digest) != 64 {
					t.Fatal("verified download failed", err)
				}
			} else {
				if err == nil {
					t.Fatal("unverified download accepted")
				}
				if _, err = root.Stat("server.jar"); !os.IsNotExist(err) {
					t.Fatal("partial artifact retained")
				}
			}
		})
	}
}
