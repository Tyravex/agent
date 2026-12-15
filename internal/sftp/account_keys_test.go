package sftp

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type accountValidator struct {
	calls    atomic.Int32
	accept   func(Credentials) bool
	received chan Credentials
}

func (v *accountValidator) Validate(_ context.Context, c Credentials) (Grant, error) {
	v.calls.Add(1)
	if v.received != nil {
		v.received <- c
	}
	if !v.accept(c) {
		return Grant{}, errors.New("denied")
	}
	return Grant{ServiceID: "service-test", NodeID: "node-test", Readable: true, ExpiresAt: time.Now().Add(time.Minute), LeaseSeconds: 20}, nil
}

type accountBackend struct{ calls atomic.Int32 }

func (b *accountBackend) Serve(_ context.Context, channel io.ReadWriteCloser, _ Grant) error {
	b.calls.Add(1)
	_, err := io.WriteString(channel, "account-key-ok")
	return err
}
func accountSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}
func accountServer(t *testing.T, v *accountValidator) (string, ssh.Signer, *accountBackend, <-chan error) {
	t.Helper()
	host := accountSigner(t)
	backend := &accountBackend{}
	server := &Server{Enabled: true, Signer: host, Validator: v, Backend: backend}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); listener.Close() })
	done := make(chan error, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		done <- server.Handle(ctx, connection)
	}()
	return listener.Addr().String(), host, backend, done
}
func accountConnect(t *testing.T, address string, host ssh.Signer, method ssh.AuthMethod) (*ssh.Client, error) {
	t.Helper()
	return ssh.Dial("tcp", address, &ssh.ClientConfig{User: "11111111-1111-4111-8111-111111111111", Auth: []ssh.AuthMethod{method}, HostKeyCallback: ssh.FixedHostKey(host.PublicKey()), Timeout: 3 * time.Second})
}
func accountRead(t *testing.T, client *ssh.Client) {
	t.Helper()
	channel, requests, err := client.OpenChannel("session", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer channel.Close()
	go ssh.DiscardRequests(requests)
	ok, err := channel.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{"sftp"}))
	if err != nil || !ok {
		t.Fatalf("SFTP rejected: %v", err)
	}
	data, err := io.ReadAll(channel)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "account-key-ok" {
		t.Fatalf("Unexpected data: %q", data)
	}
}
func accountFinished(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(4 * time.Second):
		t.Fatal("SFTP handler did not finish")
		return nil
	}
}
func TestAccountPublicKeyAuthenticatesVerifiedIdentity(t *testing.T) {
	key := accountSigner(t)
	canonical := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key.PublicKey())))
	validator := &accountValidator{accept: func(c Credentials) bool { return c.PublicKey == canonical && c.Password == "" }, received: make(chan Credentials, 1)}
	address, host, backend, done := accountServer(t, validator)
	client, err := accountConnect(t, address, host, ssh.PublicKeys(key))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	accountRead(t, client)
	client.Close()
	if err := accountFinished(t, done); err != nil {
		t.Fatal(err)
	}
	if validator.calls.Load() != 1 || backend.calls.Load() != 1 {
		t.Fatal("Authorization must precede file access")
	}
	credential := <-validator.received
	if len(credential.LeaseID) != 36 || credential.ID != "11111111-1111-4111-8111-111111111111" {
		t.Fatal("Missing bound credential identity")
	}
}
func TestAccountRevokedKeyCannotOpenFileSession(t *testing.T) {
	validator := &accountValidator{accept: func(Credentials) bool { return false }}
	address, host, backend, done := accountServer(t, validator)
	client, err := accountConnect(t, address, host, ssh.PublicKeys(accountSigner(t)))
	if err == nil {
		defer client.Close()
		session, openErr := client.NewSession()
		if openErr == nil {
			session.Close()
			t.Fatal("Denied key opened a session")
		}
		client.Close()
	}
	if accountFinished(t, done) == nil {
		t.Fatal("Denied key was accepted")
	}
	if backend.calls.Load() != 0 {
		t.Fatal("Denied key reached files")
	}
}

type refusingAccountSigner struct{ public ssh.PublicKey }

func (s refusingAccountSigner) PublicKey() ssh.PublicKey { return s.public }
func (s refusingAccountSigner) Sign(io.Reader, []byte) (*ssh.Signature, error) {
	return nil, errors.New("no private-key proof")
}
func TestAccountUnsignedProbeDoesNotAcquirePanelLease(t *testing.T) {
	validator := &accountValidator{accept: func(Credentials) bool { return true }}
	address, host, backend, done := accountServer(t, validator)
	client, err := accountConnect(t, address, host, ssh.PublicKeys(refusingAccountSigner{accountSigner(t).PublicKey()}))
	if err == nil {
		client.Close()
		t.Fatal("Unsigned public key was accepted")
	}
	_ = accountFinished(t, done)
	if validator.calls.Load() != 0 || backend.calls.Load() != 0 {
		t.Fatal("Unsigned probe reached panel authorization or file access")
	}
}
func TestAccountPasswordCredentialsRemainCompatible(t *testing.T) {
	password := strings.Repeat("a", 43)
	validator := &accountValidator{accept: func(c Credentials) bool { return c.Password == password && c.PublicKey == "" }}
	address, host, backend, done := accountServer(t, validator)
	client, err := accountConnect(t, address, host, ssh.Password(password))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	accountRead(t, client)
	client.Close()
	if err := accountFinished(t, done); err != nil {
		t.Fatal(err)
	}
	if backend.calls.Load() != 1 {
		t.Fatal("Password authentication regressed")
	}
}
