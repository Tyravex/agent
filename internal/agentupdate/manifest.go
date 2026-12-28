// Package agentupdate owns signed Agent releases, independently of the managed daemon.
package agentupdate

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(beta|rc)\.(0|[1-9][0-9]*))?$`)

type Artifact struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}
type Bundle struct {
	Platform string     `json:"platform"`
	Files    []Artifact `json:"files"`
}
type Manifest struct {
	Protocol int      `json:"protocol"`
	Version  string   `json:"version"`
	Bundles  []Bundle `json:"bundles"`
}

func PublicKey(data []byte) (ed25519.PublicKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("public key must be PEM")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, errors.New("invalid public key")
	}
	public, ok := key.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("Ed25519 public key required")
	}
	return public, nil
}
func FileNames(platform string) ([]string, error) {
	switch platform {
	case "windows/amd64":
		return []string{"tyravex-agent.exe", "tyravex-workspace-linux-amd64", "tyravex-sftp-linux-amd64"}, nil
	case "linux/amd64":
		return []string{"tyravex-agent", "tyravex-workspace-linux-amd64", "tyravex-sftp-linux-amd64"}, nil
	case "linux/arm64":
		return []string{"tyravex-agent", "tyravex-workspace-linux-arm64", "tyravex-sftp-linux-arm64"}, nil
	default:
		return nil, errors.New("unsupported platform")
	}
}
func AssetName(version, platform, name string) string {
	return "agent-" + version + "-" + strings.ReplaceAll(platform, "/", "-") + "-" + name
}
func VerifyManifest(data, signature []byte, key ed25519.PublicKey, version, platform string) (Bundle, error) {
	if len(data) > 65536 || !versionPattern.MatchString(version) {
		return Bundle{}, errors.New("PACKAGE_INVALID")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, data, sig) {
		return Bundle{}, errors.New("SIGNATURE_INVALID")
	}
	var manifest Manifest
	if json.Unmarshal(data, &manifest) != nil || manifest.Protocol != 1 || manifest.Version != version {
		return Bundle{}, errors.New("PACKAGE_INVALID")
	}
	required, err := FileNames(platform)
	if err != nil {
		return Bundle{}, errors.New("PACKAGE_INVALID")
	}
	var result *Bundle
	for _, bundle := range manifest.Bundles {
		if bundle.Platform == platform {
			if result != nil {
				return Bundle{}, errors.New("PACKAGE_INVALID")
			}
			copy := bundle
			result = &copy
		}
	}
	if result == nil || len(result.Files) != len(required) {
		return Bundle{}, errors.New("PACKAGE_INVALID")
	}
	seen := map[string]bool{}
	for _, file := range result.Files {
		valid := false
		for _, name := range required {
			if file.Name == name {
				valid = true
			}
		}
		if !valid || seen[file.Name] || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(file.SHA256) || file.Size < 1 || file.Size > 256<<20 {
			return Bundle{}, fmt.Errorf("PACKAGE_INVALID")
		}
		seen[file.Name] = true
	}
	return *result, nil
}
