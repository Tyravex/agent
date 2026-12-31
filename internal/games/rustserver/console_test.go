package rustserver

import (
	"context"
	"encoding/json"
	"github.com/coder/websocket"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrivateWebRCONTransportAndRedaction(t *testing.T) {
	password := strings.Repeat("a", 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+password {
			t.Error("unexpected credential path")
			return
		}
		connection, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer connection.CloseNow()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, raw, err := connection.Read(ctx)
		if err != nil {
			t.Error(err)
			return
		}
		var input struct {
			Identifier int
			Message    string
			Name       string
		}
		if json.Unmarshal(raw, &input) != nil || input.Identifier != 1 || input.Message != "server.port" || input.Name != "Tyravex" {
			t.Error("invalid WebRCON request")
			return
		}
		_ = connection.Write(ctx, websocket.MessageText, []byte(`{"Identifier":0,"Message":"unrelated log"}`))
		response, _ := json.Marshal(map[string]any{"Identifier": 1, "Message": "port 32370 " + password})
		_ = connection.Write(ctx, websocket.MessageText, response)
	}))
	defer server.Close()
	result, err := exchange(context.Background(), strings.Replace(server.URL, "http:", "ws:", 1)+"/"+password, password, "server.port")
	if err != nil || result["commandAccepted"] != true || result["response"] != "port 32370 [REDACTED]" {
		t.Fatalf("invalid redacted reply: %v", err)
	}
}
func TestPrivateControlsRejectInvalidFilesAndCommands(t *testing.T) {
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, input := range []string{"", " ", "status\nquit", strings.Repeat("x", 1025)} {
		if _, err := Command(root, input); err != ErrControls {
			t.Fatal("unsafe command accepted")
		}
	}
	for _, body := range []string{`{"password":"short"}`, strings.Repeat("x", 1025)} {
		if err := os.WriteFile(filepath.Join(directory, ".rust-control.json"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Command(root, "status"); err != ErrControls {
			t.Fatal("invalid credential accepted")
		}
	}
}
