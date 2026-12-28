// sign-agent-release runs only in the release job, never in the Agent or Panel.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"github.com/Tyravex/agent/internal/agentupdate"
	"os"
	"path/filepath"
)

func main() {
	directory := flag.String("directory", "release", "Release asset directory")
	version := flag.String("version", "", "Release version")
	publicPath := flag.String("public-key", "deployment/agent-update-public.pub", "Reviewed trusted public key")
	flag.Parse()
	block, _ := pem.Decode([]byte(os.Getenv("AGENT_UPDATE_SIGNING_KEY")))
	if block == nil {
		fail()
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		fail()
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		fail()
	}
	trusted, err := os.ReadFile(*publicPath)
	if err != nil || !keyMatchesPublic(key, trusted) {
		fail()
	}
	manifest := agentupdate.Manifest{Protocol: 1, Version: *version}
	for _, platform := range []string{"windows/amd64", "linux/amd64", "linux/arm64"} {
		names, err := agentupdate.FileNames(platform)
		if err != nil {
			fail()
		}
		bundle := agentupdate.Bundle{Platform: platform}
		for _, name := range names {
			data, err := os.ReadFile(filepath.Join(*directory, agentupdate.AssetName(*version, platform, name)))
			if err != nil {
				fail()
			}
			sum := sha256.Sum256(data)
			bundle.Files = append(bundle.Files, agentupdate.Artifact{Name: name, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))})
		}
		manifest.Bundles = append(manifest.Bundles, bundle)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		fail()
	}
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(key, data))
	if os.WriteFile(filepath.Join(*directory, "agent-update.json"), data, 0644) != nil || os.WriteFile(filepath.Join(*directory, "agent-update.sig"), []byte(signature+"\n"), 0644) != nil {
		fail()
	}
	fmt.Println("Agent update manifest signed; no key material was printed.")
}
func fail() {
	fmt.Fprintln(os.Stderr, "Agent release signing failed; check the protected release key and complete asset set.")
	os.Exit(1)
}

func keyMatchesPublic(key ed25519.PrivateKey, trusted []byte) bool {
	public, err := agentupdate.PublicKey(trusted)
	return err == nil && bytes.Equal(public, key.Public().(ed25519.PublicKey))
}
