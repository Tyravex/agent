package panelws

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (c *Client) FetchProjectFiles(ctx context.Context, binding protocol.EnvironmentBinding, expected protocol.ServiceGitProject) (*protocol.ProjectFilesBundle, error) {
	fail := func() (*protocol.ProjectFilesBundle, error) {
		return nil, errors.New("service project delivery unavailable")
	}
	endpoint, err := url.Parse(c.config.PanelURL)
	if err != nil || endpoint.Scheme != "https" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || binding.NodeID != c.config.NodeID {
		return fail()
	}
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/agent/nodes/" + url.PathEscape(c.config.NodeID) + "/project-files"
	body, err := json.Marshal(map[string]string{"commandId": binding.CommandID, "sessionId": binding.SessionID})
	if err != nil {
		return fail()
	}
	requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return fail()
	}
	req.Header.Set("Authorization", "Bearer "+c.config.NodeToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Encoding", "identity")
	source := c.httpClient
	if source == nil {
		source = http.DefaultClient
	}
	httpClient := *source
	// A redirect must never receive the Agent token.
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := httpClient.Do(req)
	if err != nil {
		return fail()
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated && response.StatusCode != http.StatusOK {
		return fail()
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, protocol.MaxProjectBundleBytes+1))
	if err != nil || len(data) > protocol.MaxProjectBundleBytes {
		return fail()
	}
	return protocol.DecodeProjectFiles(data, expected)
}
