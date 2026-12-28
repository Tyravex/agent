// The updater supervises only the Agent process; service containers keep their state.
package main

import (
	"context"
	"errors"
	"flag"
	"github.com/Tyravex/agent/internal/agentupdate"
	"github.com/Tyravex/agent/internal/config"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

func main() {
	configPath := flag.String("config", "config.yml", "Existing Agent YAML configuration")
	root := flag.String("state", "", "Protected absolute release/journal directory")
	initial := flag.String("initial", "", "Absolute directory containing the initial Agent and helpers")
	public := flag.String("public-key", "", "Trusted Ed25519 public key PEM file")
	flag.Parse()
	path, err := configurationPath(*configPath)
	if err != nil {
		log.Fatal("configuration must be an existing config.yml path")
	}
	if err = os.Chdir(filepath.Dir(path)); err != nil {
		log.Fatal("invalid working directory")
	}
	cfg, err := config.LoadFile(path)
	if err != nil {
		log.Fatal("Agent configuration is invalid")
	}
	key, err := os.ReadFile(*public)
	if err != nil {
		log.Fatal("trusted public key is unavailable")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	runner := agentupdate.Runner{Root: *root, Initial: *initial, Working: filepath.Dir(path), Key: key, Config: cfg}
	if err = runner.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

// Existing Agent releases load config.yml from their working directory.
// Refuse a different filename before starting a child with the wrong configuration.
func configurationPath(input string) (string, error) {
	path, err := filepath.Abs(input)
	if err != nil || filepath.Base(path) != "config.yml" {
		return "", errors.New("config.yml required")
	}
	return path, nil
}
