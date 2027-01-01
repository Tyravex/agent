package software

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

func (a Artifact) Validate() error {
	u, e := url.Parse(a.URL)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.Contains(u.Path, "/../") {
		return errors.New("SOFTWARE_ARTIFACT_INVALID")
	}
	valid := regexp.MustCompile(`^[A-Za-z0-9_.+\-]{1,80}$`)
	if !valid.MatchString(a.Version) {
		return errors.New("SOFTWARE_ARTIFACT_INVALID")
	}
	switch a.Engine {
	case "velocity", "bungeecord":
		if !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(a.SHA256) || a.Bytes < 1 || a.Bytes > 512*1048576 {
			return errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
		if a.Engine == "velocity" {
			if u.Host != "fill-data.papermc.io" || !regexp.MustCompile(`^/v1/objects/`+regexp.QuoteMeta(a.SHA256)+`/[A-Za-z0-9_.+\-]+\.jar$`).MatchString(u.Path) {
				return errors.New("SOFTWARE_ARTIFACT_INVALID")
			}
		} else if !regexp.MustCompile(`^b\d+$`).MatchString(a.Version) || a.URL != "https://github.com/SpigotMC/BungeeCord/releases/download/build/"+a.Version+"/BungeeCord.jar" {
			return errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
	case "paper", "folia":
		if !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(a.SHA256) || a.Bytes < 1 || a.Bytes > 512*1048576 || u.Host != "fill-data.papermc.io" || u.RawPath != "" || !regexp.MustCompile(`^/v1/objects/`+regexp.QuoteMeta(a.SHA256)+`/[A-Za-z0-9_.+\-]+\.jar$`).MatchString(u.Path) || strings.Contains(u.Path, "/../") {
			return errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
		if a.Engine == "folia" && (!valid.MatchString(a.GameVersion) || !regexp.MustCompile(`^\d+$`).MatchString(a.Version) || !strings.HasSuffix(a.URL, "/folia-"+a.GameVersion+"-"+a.Version+".jar")) {
			return errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
	case "fabric":
		if !valid.MatchString(a.Loader) || !valid.MatchString(a.Installer) || u.Host != "meta.fabricmc.net" || !regexp.MustCompile(`^/v2/versions/loader/[A-Za-z0-9_.+\-]{1,80}/`+regexp.QuoteMeta(a.Loader)+`/`+regexp.QuoteMeta(a.Installer)+`/server/jar$`).MatchString(u.Path) {
			return errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
	default:
		return a.validateAdditionalEngine()
	}
	return nil
}
func softwareDownloadHost(a Artifact, host, original string) bool {
	return host == original || (a.Engine == "spigot" || a.Engine == "bungeecord" || a.Engine == "arclight") && host == "release-assets.githubusercontent.com"
}
func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32"} {
		if netip.MustParsePrefix(p).Contains(ip) {
			return false
		}
	}
	return true
}
func Download(ctx context.Context, root *os.Root, a Artifact) (string, error) {
	if e := a.Validate(); e != nil {
		return "", e
	}
	u, _ := url.Parse(a.URL)
	transport := &http.Transport{Proxy: nil, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 15 * time.Second, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil || (!softwareDownloadHost(a, host, u.Hostname())) || port != "443" {
			return nil, errors.New("SOFTWARE_ARTIFACT_INVALID")
		}
		ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if e != nil || len(ips) == 0 {
			return nil, errors.New("SOFTWARE_DOWNLOAD_FAILED")
		}
		for _, ip := range ips {
			if !publicIP(ip) {
				return nil, errors.New("SOFTWARE_ARTIFACT_INVALID")
			}
		}
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if (a.Engine != "spigot" && a.Engine != "bungeecord" && a.Engine != "arclight") || len(via) > 3 || req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Port() != "" || req.URL.Hostname() != "release-assets.githubusercontent.com" {
			return errors.New("SOFTWARE_DOWNLOAD_REDIRECT")
		}
		return nil
	}}
	return download(ctx, root, a, client)
}
func download(ctx context.Context, root *os.Root, a Artifact, client *http.Client) (string, error) {
	if e := a.Validate(); e != nil {
		return "", e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if e != nil {
		return "", e
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "Tyravex-Agent-Software/1 (https://github.com/Tyravex/agent)")
	response, e := client.Do(req)
	if e != nil {
		return "", errors.New("SOFTWARE_DOWNLOAD_FAILED")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Encoding") != "" && response.Header.Get("Content-Encoding") != "identity" {
		return "", errors.New("SOFTWARE_DOWNLOAD_FAILED")
	}
	maximum := int64(512 * 1048576)
	if a.Engine == "fabric" {
		maximum = 8 * 1048576
	}
	if response.ContentLength > maximum {
		return "", errors.New("SOFTWARE_ARTIFACT_INVALID")
	}
	file, e := root.OpenFile("server.jar", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	done := false
	defer func() {
		file.Close()
		if !done {
			_ = root.Remove("server.jar")
		}
	}()
	hash := sha256.New()
	count, e := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, maximum+1))
	if e != nil || count < 1 || count > maximum || a.Bytes > 0 && count != a.Bytes {
		return "", errors.New("SOFTWARE_ARTIFACT_INVALID")
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	if a.SHA256 != "" && digest != a.SHA256 {
		return "", errors.New("SOFTWARE_ARTIFACT_INVALID")
	}
	if e = file.Sync(); e != nil {
		return "", e
	}
	if e = file.Close(); e != nil {
		return "", e
	}
	done = true
	return digest, nil
}
