package app

import (
	"context"
	"github.com/Tyravex/agent/internal/config"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRunClosesAPIWhenServiceInitializationFails(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cfg := config.Config{PanelURL: "https://panel.example.invalid", NodeID: "node-1", NodeToken: strings.Repeat("a", 64), APIToken: strings.Repeat("b", 64), APIListen: address, ServicesEnabled: true, DockerEnabled: false}
	err = Run(ctx, cfg)
	if err == nil || !strings.Contains(err.Error(), "runner stopped") {
		t.Fatalf("expected initialization failure, got %v", err)
	}
	if ctx.Err() != nil {
		t.Fatal("failed runner left the API active until timeout")
	}
	listener, err = net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("API listener retained after failure: %v", err)
	}
	_ = listener.Close()
}
