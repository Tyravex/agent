package sftp

import (
	"context"
	"crypto/subtle"
	"errors"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

type Credentials struct {
	ID        string `json:"id"`
	Password  string `json:"password,omitempty"`
	PublicKey string `json:"publicKey,omitempty"`
	LeaseID   string `json:"leaseId"`
}
type Validator interface {
	Validate(context.Context, Credentials) (Grant, error)
}
type Backend interface {
	Serve(context.Context, io.ReadWriteCloser, Grant) error
}
type Server struct {
	Enabled   bool
	Signer    ssh.Signer
	Validator Validator
	Backend   Backend
	mu        sync.Mutex
	active    map[string]bool
}

// Handle consumes an accepted connection. Listener activation belongs to the explicit deployment step.
func (s *Server) Handle(ctx context.Context, conn net.Conn) error {
	defer conn.Close()
	if !s.Enabled || s.Signer == nil || s.Validator == nil || s.Backend == nil {
		return errors.New("SFTP disabled")
	}
	var grant Grant
	var credentials Credentials
	cfg := &ssh.ServerConfig{MaxAuthTries: 3, PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if len(meta.User()) != 36 || len(password) != 43 {
			return nil, errors.New("authentication failed")
		}
		credentials = Credentials{ID: meta.User(), Password: string(password), LeaseID: leaseID()}
		var err error
		grant, err = s.Validator.Validate(ctx, credentials)
		if err != nil || !grant.Readable || grant.ExpiresAt.Before(time.Now()) || grant.LeaseSeconds < 1 || grant.LeaseSeconds > 20 {
			return nil, errors.New("authentication failed")
		}
		return &ssh.Permissions{}, nil
	}}
	cfg.PublicKeyCallback = func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if len(meta.User()) != 36 || (key.Type() != ssh.KeyAlgoED25519 && key.Type() != ssh.KeyAlgoRSA) {
			return nil, errors.New("authentication failed")
		}
		// This callback also handles unsigned probes. Defer authorization until SSH verifies possession.
		return &ssh.Permissions{Extensions: map[string]string{"account-public-key": strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))}}, nil
	}
	cfg.AddHostKey(s.Signer)
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	connection, channels, requests, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return err
	}
	defer connection.Close()
	if connection.Permissions != nil && connection.Permissions.Extensions["account-public-key"] != "" {
		credentials = Credentials{ID: connection.User(), PublicKey: connection.Permissions.Extensions["account-public-key"], LeaseID: leaseID()}
		grant, err = s.Validator.Validate(ctx, credentials)
		if err != nil || !grant.Readable || grant.ExpiresAt.Before(time.Now()) || grant.LeaseSeconds < 1 || grant.LeaseSeconds > 20 {
			return errors.New("authentication failed")
		}
	}

	_ = conn.SetDeadline(time.Time{})
	s.mu.Lock()
	if s.active == nil {
		s.active = map[string]bool{}
	}
	if s.active[grant.ServiceID] {
		s.mu.Unlock()
		return errors.New("SFTP session already active")
	}
	s.active[grant.ServiceID] = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.active, grant.ServiceID); s.mu.Unlock() }()
	sessionCtx, cancel := context.WithDeadline(ctx, grant.ExpiresAt)
	defer cancel()
	go func() { <-sessionCtx.Done(); connection.Close() }()
	go ssh.DiscardRequests(requests)
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-sessionCtx.Done():
				return
			case <-ticker.C:
				renewCtx, done := context.WithTimeout(sessionCtx, 5*time.Second)
				next, err := s.Validator.Validate(renewCtx, credentials)
				done()
				if err != nil || !sameGrant(grant, next) {
					cancel()
					return
				}
			}
		}
	}()
	used := false
	for ch := range channels {
		if used || ch.ChannelType() != "session" {
			ch.Reject(ssh.Prohibited, "SFTP only")
			continue
		}
		used = true
		channel, reqs, err := ch.Accept()
		if err != nil {
			return err
		}
		err = s.session(sessionCtx, channel, reqs, grant)
		channel.Close()
		return err
	}
	return nil
}
func (s *Server) session(ctx context.Context, ch ssh.Channel, requests <-chan *ssh.Request, grant Grant) error {
	for req := range requests {
		var name struct{ Name string }
		allowed := req.Type == "subsystem" && ssh.Unmarshal(req.Payload, &name) == nil && name.Name == "sftp"
		_ = req.Reply(allowed, nil)
		if !allowed {
			continue
		}
		go func() {
			for req := range requests {
				_ = req.Reply(false, nil)
			}
		}()
		return s.Backend.Serve(ctx, ch, grant)
	}
	return errors.New("SFTP subsystem required")
}
func sameGrant(a, b Grant) bool {
	return subtle.ConstantTimeCompare([]byte(a.ServiceID), []byte(b.ServiceID)) == 1 && a.NodeID == b.NodeID && a.Readable == b.Readable && a.Writable == b.Writable && a.Secrets == b.Secrets && a.DiskBytes == b.DiskBytes && b.ExpiresAt.Equal(a.ExpiresAt)
}
