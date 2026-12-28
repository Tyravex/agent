package agentupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const official = "https://github.com/Tyravex/agent/releases/download/v"

// Only GitHub release assets are accepted. Credentials are never attached to downloads.
func DownloadClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Hostname()
		if len(via) > 4 || req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Port() != "" || (host != "github.com" && host != "release-assets.githubusercontent.com" && host != "objects.githubusercontent.com") {
			return errors.New("DOWNLOAD_FAILED")
		}
		return nil
	}}
}
func fetch(ctx context.Context, client *http.Client, url string, max int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, errors.New("DOWNLOAD_FAILED")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, errors.New("DOWNLOAD_FAILED")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, max+1))
	if err != nil || int64(len(data)) > max {
		return nil, errors.New("DOWNLOAD_FAILED")
	}
	return data, nil
}
func Download(ctx context.Context, root, version, platform string, key []byte, progress func(string, int)) (string, error) {
	return downloadSigned(ctx, root, version, platform, key, progress, DownloadClient(), official+version+"/")
}
func downloadSigned(ctx context.Context, root, version, platform string, key []byte, progress func(string, int), client *http.Client, base string) (string, error) {
	if !versionPattern.MatchString(version) {
		return "", errors.New("PACKAGE_INVALID")
	}
	public, err := PublicKey(key)
	if err != nil {
		return "", errors.New("SIGNATURE_INVALID")
	}
	data, err := fetch(ctx, client, base+"agent-update.json", 65536)
	if err != nil {
		return "", err
	}
	signature, err := fetch(ctx, client, base+"agent-update.sig", 256)
	if err != nil {
		return "", err
	}
	progress("VERIFYING", 15)
	bundle, err := VerifyManifest(data, signature, public, version, platform)
	if err != nil {
		return "", err
	}
	// Fresh directories prevent link replacement and partial package reuse.
	stage, err := os.MkdirTemp(root, "release-"+version+"-")
	if err != nil {
		return "", errors.New("PACKAGE_INVALID")
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(stage)
		}
	}()
	for i, file := range bundle.Files {
		req, e := http.NewRequestWithContext(ctx, "GET", base+AssetName(version, platform, file.Name), nil)
		if e != nil {
			return "", errors.New("DOWNLOAD_FAILED")
		}
		response, e := client.Do(req)
		if e != nil {
			return "", errors.New("DOWNLOAD_FAILED")
		}
		target, e := os.OpenFile(filepath.Join(stage, file.Name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if e != nil {
			response.Body.Close()
			return "", errors.New("PACKAGE_INVALID")
		}
		hash := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(target, hash), io.LimitReader(response.Body, file.Size+1))
		syncErr := target.Sync()
		closeErr := target.Close()
		response.Body.Close()
		if response.StatusCode != 200 || copyErr != nil || syncErr != nil || closeErr != nil || n != file.Size || hex.EncodeToString(hash.Sum(nil)) != file.SHA256 {
			return "", errors.New("PACKAGE_INVALID")
		}
		progress("DOWNLOADING", 20+(i+1)*30/len(bundle.Files))
	}
	ok = true
	return stage, nil
}
