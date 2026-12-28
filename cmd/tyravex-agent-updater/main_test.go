package main

import (
	"path/filepath"
	"testing"
)

func TestConfigurationPathMatchesManagedAgentLoader(t *testing.T) {
	path, err := configurationPath(filepath.Join(t.TempDir(), "config.yml"))
	if err != nil || !filepath.IsAbs(path) {
		t.Fatal("expected absolute config.yml path")
	}
	if _, err := configurationPath(filepath.Join(t.TempDir(), "other.yml")); err == nil {
		t.Fatal("different config filename must be refused")
	}
}
