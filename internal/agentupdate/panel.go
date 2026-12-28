package agentupdate

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/config"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type Task struct {
	ID              string `json:"id"`
	Version         string `json:"version"`
	PreviousVersion string `json:"previousVersion"`
	Status          string `json:"status"`
}
type Poll struct {
	Task            *Task  `json:"task"`
	Connected       bool   `json:"connected"`
	ObservedVersion string `json:"observedVersion"`
}
type Panel struct {
	Config   config.Config
	ID       string
	Platform string
	Client   *http.Client
}

func NewPanel(cfg config.Config, id, platform string) (*Panel, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.PanelCAFile != "" {
		data, err := os.ReadFile(cfg.PanelCAFile)
		if err != nil {
			return nil, errors.New("cannot load panel CA")
		}
		roots, err := x509.SystemCertPool()
		if err != nil {
			roots = x509.NewCertPool()
		}
		if !roots.AppendCertsFromPEM(data) {
			return nil, errors.New("invalid panel CA")
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	}
	return &Panel{Config: cfg, ID: id, Platform: platform, Client: &http.Client{Timeout: 15 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("panel redirects are refused") }}}, nil
}
func (p *Panel) call(ctx context.Context, path string, payload any, result any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	url := strings.TrimRight(p.Config.PanelURL, "/") + "/nodes/" + p.Config.NodeID + "/agent-update-worker/" + path
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid panel URL")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Node-Token", p.Config.NodeToken)
	response, err := p.Client.Do(req)
	if err != nil {
		return errors.New("panel unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return errors.New("panel request rejected")
	}
	data, err = io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil || len(data) > 65536 {
		return errors.New("invalid panel response")
	}
	if result != nil {
		return json.Unmarshal(data, result)
	}
	return nil
}
func (p *Panel) Poll(ctx context.Context, version string) (Poll, error) {
	var result Poll
	err := p.call(ctx, "poll", map[string]any{"workerId": p.ID, "platform": p.Platform, "version": version, "protocol": 1}, &result)
	return result, err
}
func (p *Panel) Report(ctx context.Context, id, phase string, progress int, code string) error {
	return p.call(ctx, id+"/report", map[string]any{"workerId": p.ID, "phase": phase, "progress": progress, "errorCode": code}, nil)
}
