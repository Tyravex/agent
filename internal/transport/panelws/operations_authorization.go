package panelws

import (
	"context"
	"net/http"
	"time"
)

func (e *OwnershipExecution) AuthorizeManagedService(ctx context.Context, id string, run func() error) error {
	if e == nil || e.binder == nil || e.binder.syncManager == nil {
		return ErrOwnershipExecutionUnavailable
	}
	return e.binder.syncManager.WithAuthorizedService(ctx, e.nodeID, id, run)
}
func (c *Client) OperationsHTTPClient() *http.Client {
	if c == nil || c.httpClient == nil {
		return &http.Client{Timeout: 10 * time.Second}
	}
	client := *c.httpClient
	client.Timeout = 10 * time.Second
	return &client
}
func (b *ownershipExecutorBinder) OperationsEnabled() bool {
	provider, ok := b.installer.(interface{ OperationsEnabled() bool })
	return ok && provider.OperationsEnabled()
}
func (b *ownershipExecutorBinder) SftpEnabled() bool {
	provider, ok := b.installer.(interface{ SftpEnabled() bool })
	return ok && provider.SftpEnabled()
}
