package panelws

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type WorkspaceExecutor interface {
	Workspace(context.Context, protocol.WorkspaceRequest) (protocol.WorkspaceResult, error)
}

func (e *ownedInstallationExecutor) Workspace(ctx context.Context, request protocol.WorkspaceRequest) (protocol.WorkspaceResult, error) {
	executor, ok := e.installer.(WorkspaceExecutor)
	if !ok {
		return protocol.WorkspaceResult{}, ErrCommandExecutorUnavailable
	}
	var result protocol.WorkspaceResult
	err := e.withInstallation(ctx, protocol.ServiceInstallPayloadV2{NodeID: request.NodeID, ServiceID: request.ServiceID}, func(owned context.Context) error {
		var err error
		result, err = executor.Workspace(owned, request)
		return err
	})
	return result, err
}
func (b *ownershipExecutorBinder) WorkspaceEnabled() bool {
	executor, ok := b.installer.(interface{ WorkspaceEnabled() bool })
	return ok && executor.WorkspaceEnabled()
}
func (c *Client) workspaceHTTP(ctx context.Context, nodeID, sessionID, requestID, phase string, result *protocol.WorkspaceResult) (*protocol.WorkspaceRequest, error) {
	fail := errors.New("workspace delivery unavailable")
	endpoint, err := url.Parse(c.config.PanelURL)
	if err != nil || endpoint.Scheme != "https" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || nodeID != c.config.NodeID || !protocol.ValidWorkspaceID(requestID) {
		return nil, fail
	}
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/agent/nodes/" + url.PathEscape(nodeID) + "/workspace/" + requestID + "/" + phase
	var body bytes.Buffer
	contentType := "application/json"
	if result == nil {
		_ = json.NewEncoder(&body).Encode(map[string]string{"sessionId": sessionID})
	} else {
		writer := multipart.NewWriter(&body)
		_ = writer.WriteField("sessionId", sessionID)
		file, err := writer.CreateFormFile("result", "result.json")
		if err != nil {
			return nil, fail
		}
		if err = json.NewEncoder(file).Encode(result); err != nil {
			return nil, fail
		}
		_ = writer.Close()
		contentType = writer.FormDataContentType()
	}
	if body.Len() > 12*1024*1024 {
		return nil, fail
	}
	requestCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, endpoint.String(), &body)
	if err != nil {
		return nil, fail
	}
	request.Header.Set("Authorization", "Bearer "+c.config.NodeToken)
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Accept-Encoding", "identity")
	source := c.httpClient
	if source == nil {
		source = http.DefaultClient
	}
	client := *source
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, fail
	}
	defer response.Body.Close()
	if response.StatusCode != 200 && response.StatusCode != 201 {
		return nil, fail
	}
	if result != nil {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 12*1024*1024+1))
	if err != nil || len(data) > 12*1024*1024 {
		return nil, fail
	}
	var value protocol.WorkspaceRequest
	if decodeStrict(data, &value) != nil || value.NodeID != nodeID || value.RequestID != requestID {
		return nil, fail
	}
	return &value, nil
}

type workspaceBinding struct {
	RequestID string `json:"requestId"`
	ServiceID string `json:"serviceId"`
}

func (s *Session) handleWorkspace(ctx context.Context, raw json.RawMessage) error {
	var binding workspaceBinding
	if protocol.RejectDuplicateJSONKeys(raw) != nil || decodeStrict(raw, &binding) != nil || !protocol.ValidWorkspaceID(binding.RequestID) || binding.ServiceID == "" || len(binding.ServiceID) > 64 {
		return errors.New("invalid workspace request")
	}
	if s.workspaceExecutor == nil || s.workspaceClient == nil || s.ownership == nil || s.workspaceQueue == nil {
		return ErrCommandExecutorUnavailable
	}
	if err := s.ownership.checkActive(ctx); err != nil {
		return err
	}
	reject := func() {
		_, _ = s.workspaceClient.workspaceHTTP(ctx, s.welcome.NodeID, s.welcome.SessionID, binding.RequestID, "result", &protocol.WorkspaceResult{OK: false, Error: "WORKSPACE_BUSY"})
	}
	if !s.workspaceQueue.submit(ctx, func() { s.runWorkspace(ctx, binding) }, reject) {
		go reject()
	}
	return nil
}
func (s *Session) runWorkspace(ctx context.Context, binding workspaceBinding) {
	operationCtx, cancel := context.WithTimeout(ctx, 960*time.Second)
	defer cancel()
	request, err := s.workspaceClient.workspaceHTTP(operationCtx, s.welcome.NodeID, s.welcome.SessionID, binding.RequestID, "request", nil)
	if err != nil {
		return
	}
	if request.ServiceID != binding.ServiceID {
		return
	}
	var result protocol.WorkspaceResult
	if request.Operation == "software.apply" {
		operationCtx = software.WithProgress(operationCtx, func(phase string, progress int) {
			update, cancel := context.WithTimeout(operationCtx, 2*time.Second)
			defer cancel()
			_, _ = s.workspaceClient.workspaceHTTP(update, s.welcome.NodeID, s.welcome.SessionID, binding.RequestID, "progress", &protocol.WorkspaceResult{OK: true, Data: map[string]any{"phase": phase, "progress": progress}})
		})
	}
	if request.Operation == "runtime.command-status" {
		result = protocol.WorkspaceResult{OK: true, Data: map[string]any{"lifecycleIdle": s.workspaceClient.lifecycleIdle()}}
	} else {
		result, err = s.workspaceExecutor.Workspace(operationCtx, *request)
	}
	if err != nil {
		code := "WORKSPACE_OPERATION_FAILED"
		candidate := err.Error()
		valid := len(candidate) > 0 && len(candidate) < 64
		for _, r := range candidate {
			if !(r >= 'A' && r <= 'Z') && r != '_' {
				valid = false
			}
		}
		if valid {
			code = candidate
		}
		result = protocol.WorkspaceResult{OK: false, Error: code}
	}
	// Delivery retries never re-execute the filesystem operation.
	for attempt := 0; attempt < 3 && operationCtx.Err() == nil; attempt++ {
		if _, err = s.workspaceClient.workspaceHTTP(operationCtx, s.welcome.NodeID, s.welcome.SessionID, binding.RequestID, "result", &result); err == nil {
			return
		}
		select {
		case <-operationCtx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
