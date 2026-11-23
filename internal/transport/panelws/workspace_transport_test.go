package panelws

import (
	"context"
	"encoding/json"
	"github.com/Tyravex/agent/internal/config"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestWorkspaceTLSBindingAndMultipartDelivery(t *testing.T) {
	id := "12345678-1234-1234-1234-123456789abc"
	var results atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private-node-token" {
			t.Error("missing node authentication")
			w.WriteHeader(403)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/request") {
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			if body["sessionId"] != "session-1" {
				t.Error("missing session binding")
			}
			json.NewEncoder(w).Encode(protocol.WorkspaceRequest{RequestID: id, ServiceID: "service-1", NodeID: "node-1", Operation: "files.read"})
			return
		}
		if err := r.ParseMultipartForm(12 * 1024 * 1024); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("sessionId") != "session-1" {
			t.Error("missing multipart session")
		}
		file, _, err := r.FormFile("result")
		if err != nil {
			t.Error(err)
			return
		}
		defer file.Close()
		bytes, _ := io.ReadAll(file)
		var result protocol.WorkspaceResult
		if json.Unmarshal(bytes, &result) != nil || !result.OK || result.Data["contentBase64"] != "cHJpdmF0ZQ==" {
			t.Error("invalid result")
		}
		results.Add(1)
		w.WriteHeader(201)
	}))
	defer server.Close()
	client := &Client{config: config.Config{PanelURL: server.URL, NodeID: "node-1", NodeToken: "private-node-token"}, httpClient: server.Client()}
	request, err := client.workspaceHTTP(context.Background(), "node-1", "session-1", id, "request", nil)
	if err != nil || request.ServiceID != "service-1" {
		t.Fatal("request binding failed", err)
	}
	_, err = client.workspaceHTTP(context.Background(), "node-1", "session-1", id, "result", &protocol.WorkspaceResult{OK: true, Data: map[string]any{"contentBase64": "cHJpdmF0ZQ=="}})
	if err != nil || results.Load() != 1 {
		t.Fatal("result delivery failed", err)
	}
}
func TestWorkspaceRejectsHTTPAndRedirects(t *testing.T) {
	id := "12345678-1234-1234-1234-123456789abc"
	var hits atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer target.Close()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 307) }))
	defer server.Close()
	client := &Client{config: config.Config{PanelURL: server.URL, NodeID: "node-1", NodeToken: "private"}, httpClient: server.Client()}
	if _, err := client.workspaceHTTP(context.Background(), "node-1", "session-1", id, "request", nil); err == nil {
		t.Fatal("accepted redirect")
	}
	if hits.Load() != 0 {
		t.Fatal("forwarded node token across redirect")
	}
	client.config.PanelURL = "http://127.0.0.1:3000"
	if _, err := client.workspaceHTTP(context.Background(), "node-1", "session-1", id, "request", nil); err == nil {
		t.Fatal("accepted plain HTTP")
	}
}
