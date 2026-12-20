package workspacefs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"github.com/Tyravex/agent/internal/minecraftproxy"
	"github.com/Tyravex/agent/internal/software"
	"os"
	"runtime"
	"strings"
	"time"
)

// Set permissions before transferring ownership: helpers deliberately lack CAP_FOWNER.
func proxySecretWrite(root *os.Root, data []byte) error {
	if err := check(root, "forwarding.secret", true, false); err != nil {
		return err
	}
	temporary := ".tyravex-proxy-" + randomID() + ".tmp"
	file, err := root.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(temporary)
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if err == nil {
		err = file.Chmod(0600)
	}
	if err == nil && runtime.GOOS != "windows" {
		err = file.Chown(1000, 1000)
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Rename(temporary, "forwarding.secret")
}

// The forwarding secret stays in the owned volume and is never returned in job results.
func configureMinecraftProxy(root *os.Root, settings *minecraftproxy.Settings) error {
	if settings == nil {
		return errors.New("PROXY_CONFIGURATION_INVALID")
	}
	name, body, err := settings.Render()
	if err != nil {
		return err
	}
	if settings.Engine == "velocity" {
		var secret []byte
		if _, err = root.Lstat("forwarding.secret"); os.IsNotExist(err) {
			value := make([]byte, 32)
			if _, err = rand.Read(value); err != nil {
				return err
			}
			secret = []byte(hex.EncodeToString(value))
		} else if err != nil {
			return err
		} else {
			if err = check(root, "forwarding.secret", false, false); err != nil {
				return err
			}
			info, err := root.Stat("forwarding.secret")
			if err != nil || !info.Mode().IsRegular() || info.Size() < 16 || info.Size() > 4096 {
				return errors.New("PROXY_FORWARDING_SECRET_INVALID")
			}
			secret, err = root.ReadFile("forwarding.secret")
			if err != nil || len(strings.TrimSpace(string(secret))) < 16 || strings.ContainsAny(strings.TrimSpace(string(secret)), "\r\n\x00") {
				return errors.New("PROXY_FORWARDING_SECRET_INVALID")
			}
		}
		if err = proxySecretWrite(root, secret); err != nil {
			return err
		}
	}
	return mcAtomic(root, name, body)
}
func installMinecraftProxy(root *os.Root, req Request) (map[string]any, error) {
	if req.ProxySettings == nil || req.SoftwareArtifact == nil || req.SoftwareArtifact.Engine != req.ProxySettings.Engine || req.ProxySettings.Validate() != nil {
		return nil, errors.New("PROXY_CONFIGURATION_INVALID")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := software.Download(ctx, root, *req.SoftwareArtifact); err != nil {
		return nil, err
	}
	if err := root.Chmod("server.jar", 0644); err != nil {
		return nil, err
	}
	if err := root.Chown("server.jar", 1000, 1000); err != nil {
		return nil, err
	}
	if err := configureMinecraftProxy(root, req.ProxySettings); err != nil {
		return nil, err
	}
	return map[string]any{"installed": true}, nil
}
