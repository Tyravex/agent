package minecraft

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"time"
)

const maxArtifactBytes = 512 * 1024 * 1024

type Artifact struct {
	Version   string `json:"version"`
	URL       string `json:"url"`
	SHA1      string `json:"sha1"`
	Bytes     int64  `json:"bytes"`
	JavaMajor int    `json:"javaMajor"`
}

func (a Artifact) Validate() error {
	if !regexp.MustCompile(`^[A-Za-z0-9_.+ -]{1,100}$`).MatchString(a.Version) ||
		!regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(a.SHA1) ||
		a.URL != "https://piston-data.mojang.com/v1/objects/"+a.SHA1+"/server.jar" ||
		a.Bytes < 1 || a.Bytes > maxArtifactBytes {
		return errors.New("invalid official Minecraft artifact")
	}
	switch a.JavaMajor {
	case 8, 16, 17, 21, 25:
		return nil
	default:
		return errors.New("unsupported Minecraft Java runtime")
	}
}

// Download writes into an already confined service directory. Existing data is preserved.
// Neither a partial download nor a failed digest check publishes server.jar.
func Download(ctx context.Context, root *os.Root, artifact Artifact) error {
	if err := artifact.Validate(); err != nil {
		return err
	}
	transport := &http.Transport{
		Proxy:                 nil,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil || host != "piston-data.mojang.com" || port != "443" {
				return nil, errors.New("invalid Minecraft download host")
			}
			addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(addresses) == 0 {
				return nil, errors.New("Minecraft download DNS unavailable")
			}
			for _, ip := range addresses {
				if !publicAddress(ip) {
					return nil, errors.New("unsafe Minecraft download address")
				}
			}
			dialer := &net.Dialer{Timeout: 10 * time.Second}
			return dialer.DialContext(ctx, network, net.JoinHostPort(addresses[0].String(), port))
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		Timeout:   3 * time.Minute,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return errors.New("Minecraft download redirects forbidden")
		},
	}
	return download(ctx, root, artifact, client)
}

func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, prefix := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32"} {
		if netip.MustParsePrefix(prefix).Contains(ip) {
			return false
		}
	}
	return true
}

func download(ctx context.Context, root *os.Root, artifact Artifact, client *http.Client) error {
	if err := artifact.Validate(); err != nil {
		return err
	}
	if _, err := root.Lstat("server.jar"); err == nil || !os.IsNotExist(err) {
		return errors.New("existing Minecraft server JAR was preserved")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, artifact.URL, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("User-Agent", "Tyravex-Agent-Minecraft/1")
	response, err := client.Do(request)
	if err != nil {
		return errors.New("Minecraft server download unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || (response.Header.Get("Content-Encoding") != "" && response.Header.Get("Content-Encoding") != "identity") ||
		(response.ContentLength >= 0 && response.ContentLength != artifact.Bytes) {
		return errors.New("invalid Minecraft download response")
	}
	temporary := fmt.Sprintf(".minecraft-download-%d.tmp", time.Now().UnixNano())
	file, err := root.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("Minecraft download staging unavailable")
	}
	defer root.Remove(temporary)
	digest := sha1.New()
	written, copyErr := io.Copy(io.MultiWriter(file, digest), io.LimitReader(response.Body, artifact.Bytes+1))
	syncErr := file.Sync()
	closeErr := file.Close()
	if copyErr != nil || syncErr != nil || closeErr != nil || written != artifact.Bytes || hex.EncodeToString(digest.Sum(nil)) != artifact.SHA1 {
		return errors.New("Minecraft server artifact verification failed")
	}
	// Link provides atomic no-replace publication, unlike Rename on Unix.
	if err := root.Link(temporary, "server.jar"); err != nil {
		return errors.New("Minecraft server artifact publication failed")
	}
	return nil
}
