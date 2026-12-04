package app

import (
	"context"
	"errors"
	"github.com/Tyravex/agent/internal/installation"
	"github.com/Tyravex/agent/internal/serviceops"
	subsystem "github.com/Tyravex/agent/internal/sftp"
	"golang.org/x/crypto/ssh"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type additionalServiceState struct {
	operations *serviceops.Synchronizer
	sftp       *subsystem.Server
	listen     string
}

func enabledEnv(name string) (bool, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return false, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, errors.New("invalid additional services flag")
	}
	return value, nil
}
func (r *Runner) prepareAdditionalServices(manager *installation.Manager, client *http.Client) (*installation.OperationsManager, error) {
	managed := &installation.OperationsManager{Manager: manager}
	ops, err := enabledEnv("TYRAVEX_OPERATIONS_ENABLED")
	if err != nil {
		return nil, err
	}
	sftpEnabled, err := enabledEnv("TYRAVEX_SFTP_ENABLED")
	if err != nil {
		return nil, err
	}
	if !ops && !sftpEnabled {
		return managed, nil
	}
	additional := &additionalServiceState{}
	owned := func(id string) bool {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		return r.ownership != nil && r.ownership.AuthorizeManagedService(ctx, id, func() error { return nil }) == nil
	}
	if ops {
		store, err := serviceops.NewFileStore(filepath.Join(r.config.ServiceStateDirectory, "operations"))
		if err != nil {
			return nil, err
		}
		runtime := &installation.OperationsRuntime{Manager: manager, Ownership: owned}
		controller := serviceops.New(store, runtime)
		managed.Controller = controller
		additional.operations = &serviceops.Synchronizer{Controller: controller, Client: client, PanelURL: r.config.PanelURL, NodeID: r.config.NodeID, Token: r.config.NodeToken, Prepare: runtime.ConfigureControlledRestarts}
	}
	if sftpEnabled {
		managed.Sftp = true
		listen := os.Getenv("TYRAVEX_SFTP_LISTEN")
		if listen == "" {
			listen = "127.0.0.1:2022"
		}
		host, port, err := net.SplitHostPort(listen)
		if err != nil || net.ParseIP(host) == nil {
			return nil, errors.New("SFTP listen must be an explicit IP and port")
		}
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return nil, errors.New("invalid SFTP port")
		}
		keyPath := os.Getenv("TYRAVEX_SFTP_HOST_KEY")
		if !filepath.IsAbs(keyPath) {
			return nil, errors.New("SFTP host key requires an absolute path")
		}
		info, err := os.Lstat(keyPath)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 16384 {
			return nil, errors.New("SFTP host key unavailable")
		}
		if info.Mode().Perm()&0077 != 0 && os.PathSeparator != '\\' {
			return nil, errors.New("SFTP host key must be owner-only")
		}
		data, err := os.ReadFile(keyPath)
		if err != nil {
			return nil, errors.New("SFTP host key unavailable")
		}
		signer, err := ssh.ParsePrivateKey(data)
		for i := range data {
			data[i] = 0
		}
		if err != nil {
			return nil, errors.New("invalid SFTP host key")
		}
		helper := os.Getenv("TYRAVEX_SFTP_HELPER")
		if !filepath.IsAbs(helper) {
			return nil, errors.New("SFTP helper requires an absolute path")
		}
		additional.listen = listen
		additional.sftp = &subsystem.Server{Enabled: true, Signer: signer, Validator: &subsystem.PanelValidator{Client: client, PanelURL: r.config.PanelURL, NodeID: r.config.NodeID, NodeToken: r.config.NodeToken}, Backend: &subsystem.DockerBackend{HelperPath: helper, DockerHost: r.config.DockerHost, Image: "busybox:1.37", Check: manager.SftpGuard(owned)}}
	}
	r.additionalServices = additional
	return managed, nil
}
func (r *Runner) runAdditionalServices(ctx context.Context) {
	if r.additionalServices == nil {
		return
	}
	additional := r.additionalServices
	if additional.operations != nil {
		go additional.operations.Run(ctx)
	}
	if additional.sftp == nil {
		return
	}
	go func() {
		listener, err := net.Listen("tcp", additional.listen)
		if err != nil {
			log.Print("SFTP listener unavailable")
			return
		}
		defer listener.Close()
		go func() { <-ctx.Done(); listener.Close() }()
		connections := make(chan struct{}, 32)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			select {
			case connections <- struct{}{}:
				go func() { defer func() { <-connections }(); _ = additional.sftp.Handle(ctx, conn) }()
			default:
				conn.Close()
			}
		}
	}()
}
