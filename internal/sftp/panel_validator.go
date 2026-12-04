package sftp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func leaseID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b)
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

type PanelValidator struct {
	Client    *http.Client
	PanelURL  string
	NodeID    string
	NodeToken string
}

func (v *PanelValidator) Validate(ctx context.Context, c Credentials) (Grant, error) {
	var grant Grant
	u, err := url.Parse(v.PanelURL)
	if err != nil || u.Host == "" || u.User != nil {
		return grant, errors.New("invalid panel URL")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1")) {
		return grant, errors.New("SFTP authentication requires TLS")
	}
	payload, _ := json.Marshal(c)
	endpoint := strings.TrimRight(v.PanelURL, "/") + "/agent/nodes/" + url.PathEscape(v.NodeID) + "/sftp/validate"
	request, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(payload))
	if err != nil {
		return grant, err
	}
	request.Header.Set("Authorization", "Bearer "+v.NodeToken)
	request.Header.Set("Content-Type", "application/json")
	client := v.Client
	if client == nil {
		client = &http.Client{}
	}
	copyClient := *client
	copyClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := copyClient.Do(request)
	if err != nil {
		return grant, errors.New("SFTP authorization unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 && response.StatusCode != 201 {
		return grant, errors.New("SFTP authorization denied")
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&grant); err != nil || grant.NodeID != v.NodeID || !serviceID.MatchString(grant.ServiceID) {
		return Grant{}, fmt.Errorf("invalid SFTP authorization")
	}
	return grant, nil
}
