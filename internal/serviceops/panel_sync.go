package serviceops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Synchronizer struct {
	Controller *Controller
	Client     *http.Client
	PanelURL   string
	NodeID     string
	Token      string
	Prepare    func(context.Context, string) error
	prepared   map[string]int
}

func (s *Synchronizer) request(ctx context.Context, method, endpoint string, body any, result any) error {
	u, err := url.Parse(s.PanelURL)
	if err != nil || u.Host == "" || u.User != nil {
		return errors.New("invalid panel URL")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1")) {
		return errors.New("runtime synchronization requires TLS")
	}
	var payload []byte
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(s.PanelURL, "/")+"/agent/nodes/"+url.PathEscape(s.NodeID)+"/operations/"+endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.Token)
	req.Header.Set("Content-Type", "application/json")
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	copy := *client
	copy.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := copy.Do(req)
	if err != nil {
		return errors.New("runtime synchronization unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 && response.StatusCode != 201 {
		return errors.New("runtime synchronization denied")
	}
	return json.NewDecoder(io.LimitReader(response.Body, 512*1024)).Decode(result)
}
func (s *Synchronizer) Step(ctx context.Context) error {
	if s.Controller == nil || s.Prepare == nil {
		return errors.New("runtime synchronizer not configured")
	}
	var payload struct {
		Available bool     `json:"available"`
		Policies  []Policy `json:"policies"`
	}
	if err := s.request(ctx, "GET", "policies", nil, &payload); err != nil {
		return err
	}
	if !payload.Available {
		return nil
	}
	for _, p := range payload.Policies {
		if !valid(p) {
			return errors.New("invalid synchronized runtime policy")
		}
		if s.prepared == nil {
			s.prepared = map[string]int{}
		}
		if p.Version > 0 && s.prepared[p.ServiceID] != p.Version {
			if err := s.Prepare(ctx, p.ServiceID); err != nil {
				continue
			}
			s.prepared[p.ServiceID] = p.Version
		}
		if err := s.Controller.Apply(p); err != nil {
			return err
		}
		if err := s.Controller.Tick(ctx, p.ServiceID); err != nil {
			continue
		}
		events, err := s.Controller.Outbox(p.ServiceID)
		if err != nil {
			return err
		}
		if len(events) > 100 {
			events = events[:100]
		}
		if len(events) > 0 {
			var ack struct {
				Accepted []string `json:"accepted"`
			}
			if err = s.request(ctx, "POST", "events", events, &ack); err != nil {
				return err
			}
			if err = s.Controller.Acknowledge(p.ServiceID, ack.Accepted); err != nil {
				return err
			}
		}
	}
	return nil
}
func (s *Synchronizer) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		step, cancel := context.WithTimeout(ctx, 30*time.Second)
		_ = s.Step(step)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
