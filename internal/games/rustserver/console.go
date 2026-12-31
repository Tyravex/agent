// Package rustserver implements Rust's private WebRCON transport, never an exposed admin port.
package rustserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/coder/websocket"
)

var ErrControls = errors.New("RUST_CONTROLS_UNAVAILABLE")
var passwordPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// Credentials are read inside the volume helper; URLs and transport errors must never reach logs.
func Command(data *os.Root, input string) (map[string]any, error) {
	if len(input) < 1 || len(input) > 1024 || strings.TrimSpace(input) == "" {
		return nil, ErrControls
	}
	for _, r := range input {
		if unicode.IsControl(r) {
			return nil, ErrControls
		}
	}
	metadata, err := data.Lstat(".rust-control.json")
	if err != nil || !metadata.Mode().IsRegular() || metadata.Size() > 1024 {
		return nil, ErrControls
	}
	file, err := data.Open(".rust-control.json")
	if err != nil {
		return nil, ErrControls
	}
	defer file.Close()
	var credentials struct {
		Password string `json:"password"`
	}
	if json.NewDecoder(io.LimitReader(file, 1025)).Decode(&credentials) != nil || !passwordPattern.MatchString(credentials.Password) {
		return nil, ErrControls
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exchange(ctx, "ws://127.0.0.1:28017/"+credentials.Password, credentials.Password, input)
}

// The endpoint is fixed by Command; this boundary also permits real WebSocket transport tests.
func exchange(ctx context.Context, endpoint, password, input string) (map[string]any, error) {
	connection, _, err := websocket.Dial(ctx, endpoint, nil)
	if err != nil {
		return nil, ErrControls
	}
	defer connection.CloseNow()
	connection.SetReadLimit(65536)
	payload, _ := json.Marshal(struct {
		Identifier int
		Message    string
		Name       string
	}{1, input, "Tyravex"})
	if connection.Write(ctx, websocket.MessageText, payload) != nil {
		return nil, ErrControls
	}
	// Quit closes its connection during process teardown; actual success is confirmed by container exit.
	if input == "quit" {
		return map[string]any{"commandAccepted": true}, nil
	}
	for attempt := 0; attempt < 32; attempt++ {
		_, raw, err := connection.Read(ctx)
		if err != nil {
			return nil, ErrControls
		}
		var response struct {
			Identifier int
			Message    string
		}
		if json.Unmarshal(raw, &response) != nil {
			return nil, ErrControls
		}
		if response.Identifier == 1 {
			// A console query may print the credential: redact it before returning application output.
			return map[string]any{"commandAccepted": true, "response": strings.ReplaceAll(response.Message, password, "[REDACTED]")}, nil
		}
	}
	return nil, ErrControls
}
