package panelws

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"github.com/Tyravex/agent/internal/config"
	"net/http"
	"os"
)

// NewClientWithCAFile adds an explicitly configured CA without weakening hostname or chain verification.
func NewClientWithCAFile(cfg config.Config) (*Client, error) {
	if cfg.PanelCAFile == "" {
		return NewClient(cfg), nil
	}
	data, err := os.ReadFile(cfg.PanelCAFile)
	if err != nil || len(data) > 1048576 {
		return nil, errors.New("Panel CA file unavailable")
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		roots = x509.NewCertPool()
	}
	if !roots.AppendCertsFromPEM(data) {
		return nil, errors.New("Panel CA file contains no certificates")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	return NewClientWithHTTPClient(cfg, &http.Client{Transport: transport}), nil
}
