package agentupdate

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"github.com/Tyravex/agent/internal/buildinfo"
	"github.com/Tyravex/agent/internal/config"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

// The test executable doubles as a managed daemon fixture, exercising actual process switches.
func TestMain(m *testing.M) {
	if os.Getenv("TYRAVEX_UPDATE_PROCESS_FIXTURE") == "1" {
		binary, _ := os.Executable()
		data, _ := os.ReadFile(filepath.Join(filepath.Dir(binary), "version.txt"))
		version := string(data)
		info := buildinfo.Info{Version: version, OS: runtime.GOOS, Arch: runtime.GOARCH}
		if len(os.Args) > 1 && os.Args[1] == "version" {
			_ = json.NewEncoder(os.Stdout).Encode(info)
			os.Exit(0)
		}
		http.HandleFunc("/api/v1/status", func(w http.ResponseWriter, r *http.Request) {
			if _, err := os.Stat(filepath.Join(filepath.Dir(binary), "unhealthy")); err == nil {
				w.WriteHeader(503)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"version": info, "nodeId": "test-node", "ownershipState": "READY"})
		})
		_ = http.ListenAndServe(os.Getenv("TYRAVEX_UPDATE_FIXTURE_LISTEN"), nil)
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func copyFixture(t *testing.T, directory, version string) {
	t.Helper()
	binary, _ := os.Executable()
	source, err := os.Open(binary)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	target, err := os.OpenFile(Binary(directory), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(target, source)
	target.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, "version.txt"), []byte(version), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestManagedReleaseSwitchAndRollback(t *testing.T) {
	for _, unhealthy := range []bool{false, true} {
		t.Run(fmt.Sprint("unhealthy=", unhealthy), func(t *testing.T) {
			root := t.TempDir()
			initial := t.TempDir()
			working := t.TempDir()
			copyFixture(t, initial, "1.0.0")
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			address := listener.Addr().String()
			listener.Close()
			t.Setenv("TYRAVEX_UPDATE_PROCESS_FIXTURE", "1")
			t.Setenv("TYRAVEX_UPDATE_FIXTURE_LISTEN", address)
			public, _, _ := ed25519.GenerateKey(rand.Reader)
			der, _ := x509.MarshalPKIXPublicKey(public)
			key := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
			var mu sync.Mutex
			ready := false
			finished := false
			phases := []string{}
			terminalPhase := make(chan string, 1)
			cfg := config.Config{NodeID: "test-node", NodeToken: "test-node-token", APIToken: "test-local-token", APIListen: address}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Node-Token") != cfg.NodeToken {
					w.WriteHeader(401)
					return
				}
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				mu.Lock()
				defer mu.Unlock()
				if filepath.Base(r.URL.Path) == "poll" {
					info, e := Health(r.Context(), cfg)
					response := map[string]any{"connected": e == nil, "observedVersion": info.Version, "task": nil}
					if ready && !finished {
						response["task"] = Task{ID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", Version: "1.0.1", PreviousVersion: "1.0.0", Status: "RUNNING"}
					}
					_ = json.NewEncoder(w).Encode(response)
					if e == nil {
						ready = true
					}
					return
				}
				phase, _ := body["phase"].(string)
				phases = append(phases, phase)
				if phase == "COMPLETED" || phase == "ROLLED_BACK" {
					if !finished {
						finished = true
						terminalPhase <- phase
					}
				}
				_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
			}))
			defer server.Close()
			cfg.PanelURL = server.URL
			runner := Runner{Root: root, Initial: initial, Working: working, Key: key, Config: cfg, healthTimeout: 2 * time.Second, interval: 100 * time.Millisecond}
			runner.download = func(ctx context.Context, root, version, platform string, key []byte, progress func(string, int)) (string, error) {
				stage, err := os.MkdirTemp(root, "release-fixture-")
				if err != nil {
					return "", err
				}
				copyFixture(t, stage, version)
				if unhealthy {
					_ = os.WriteFile(filepath.Join(stage, "unhealthy"), nil, 0600)
				}
				progress("VERIFYING", 40)
				return stage, nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- runner.Run(ctx) }()
			select {
			case phase := <-terminalPhase:
				want := "COMPLETED"
				if unhealthy {
					want = "ROLLED_BACK"
				}
				if phase != want {
					t.Fatalf("phase=%s want=%s", phase, want)
				}
				health, err := Health(ctx, cfg)
				if err != nil {
					t.Fatal(err)
				}
				expected := "1.0.1"
				if unhealthy {
					expected = "1.0.0"
				}
				if health.Version != expected {
					t.Fatalf("wrong live release: %s", health.Version)
				}
			case err := <-done:
				t.Fatalf("worker exited before outcome: %v", err)
			case <-ctx.Done():
				t.Fatal("switch timeout")
			}
			cancel()
			select {
			case <-done:
			case <-time.After(20 * time.Second):
				t.Fatal("worker did not stop")
			}
			if _, err := os.Stat(filepath.Join(initial, "version.txt")); err != nil {
				t.Fatal("previous release was removed")
			}
		})
	}
}

func TestInterruptedSwitchRestoresJournalWithoutReplayingDownload(t *testing.T) {
	root := t.TempDir()
	initial := t.TempDir()
	working := t.TempDir()
	copyFixture(t, initial, "1.0.0")
	candidate, err := os.MkdirTemp(root, "release-interrupted-")
	if err != nil {
		t.Fatal(err)
	}
	copyFixture(t, candidate, "1.0.1")
	state, err := ReadState(root, initial)
	if err != nil {
		t.Fatal(err)
	}
	state.Directory = candidate
	state.Version = "1.0.1"
	state.Journal = &Journal{Task: Task{ID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", Version: "1.0.1", PreviousVersion: "1.0.0"}, PreviousDirectory: initial, Phase: "RESTARTING", Progress: 75}
	if err = WriteState(root, state); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	t.Setenv("TYRAVEX_UPDATE_PROCESS_FIXTURE", "1")
	t.Setenv("TYRAVEX_UPDATE_FIXTURE_LISTEN", address)
	public, _, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(public)
	key := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	cfg := config.Config{NodeID: "test-node", NodeToken: "test-node-token", APIToken: "test-local-token", APIListen: address}
	confirmed := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if filepath.Base(r.URL.Path) == "poll" {
			info, e := Health(r.Context(), cfg)
			_ = json.NewEncoder(w).Encode(map[string]any{"connected": e == nil, "observedVersion": info.Version})
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["phase"] == "ROLLED_BACK" {
			select {
			case confirmed <- fmt.Sprint(body["errorCode"]):
			default:
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	}))
	defer server.Close()
	cfg.PanelURL = server.URL
	runner := Runner{Root: root, Initial: initial, Working: working, Key: key, Config: cfg, healthTimeout: 3 * time.Second, interval: 100 * time.Millisecond}
	runner.download = func(context.Context, string, string, string, []byte, func(string, int)) (string, error) {
		t.Error("recovery replayed a download")
		return "", fmt.Errorf("forbidden replay")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	select {
	case code := <-confirmed:
		if code != "RECOVERED_AFTER_RESTART" {
			t.Fatal(code)
		}
	case err := <-done:
		t.Fatalf("worker exited: %v", err)
	case <-ctx.Done():
		t.Fatal("recovery timed out")
	}
	info, err := Health(ctx, cfg)
	if err != nil || info.Version != "1.0.0" {
		t.Fatalf("previous release not active: %+v %v", info, err)
	}
	cancel()
	<-done
}
