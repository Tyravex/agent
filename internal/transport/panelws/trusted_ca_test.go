package panelws

import (
	"encoding/pem"
	"github.com/Tyravex/agent/internal/config"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestConfiguredCAUsesVerifiedTLS(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	client, err := NewClientWithCAFile(config.Config{PanelCAFile: path})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.httpClient.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 204 {
		t.Fatal("trusted server request failed")
	}
	transport := client.httpClient.Transport.(*http.Transport)
	if transport.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("TLS verification disabled")
	}
	transport.CloseIdleConnections()
}
func TestConfiguredCARejectsMissingAndInvalidFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.pem")
	if _, err := NewClientWithCAFile(config.Config{PanelCAFile: path}); err == nil {
		t.Fatal("missing CA accepted")
	}
	if err := os.WriteFile(path, []byte("not a certificate"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewClientWithCAFile(config.Config{PanelCAFile: path}); err == nil {
		t.Fatal("invalid CA accepted")
	}
}
