package installation

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Tyravex/agent/internal/games/nativearchive"
	"github.com/Tyravex/agent/internal/games/steamgames"
	dockerRuntime "github.com/Tyravex/agent/internal/runtime/docker"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Opt-in acceptance uses the real installation manager and only its own labeled resources.
func TestNativeSteamLiveRecipe(t *testing.T) {
	testNativeLiveRecipe(t, os.Getenv("TYRAVEX_NATIVE_STEAM_LIVE"), false)
}
func TestNativeArchiveLiveRecipe(t *testing.T) {
	testNativeLiveRecipe(t, os.Getenv("TYRAVEX_NATIVE_ARCHIVE_LIVE"), true)
}

// Test metadata is independent of the provisioning family; the actual payload keeps their contracts distinct.
type nativeLiveRecipe struct {
	ID       string `json:"id"`
	AppID    int    `json:"appId"`
	Binary   string `json:"binary"`
	MemoryMB int64  `json:"memoryMb"`
	DiskMB   int64  `json:"diskMb"`
	Ports    []struct {
		Name       string `json:"name"`
		Protocol   string `json:"protocol"`
		HostOffset int    `json:"hostOffset"`
		Purpose    string `json:"purpose"`
	} `json:"ports"`
	Variables []struct {
		Name string `json:"name"`
	} `json:"variables"`
	PrimaryPortRange *struct {
		Minimum int `json:"minimum"`
	} `json:"primaryPortRange"`
	ReadyPattern       string `json:"readyPattern"`
	ReadyProbe         string `json:"readyProbe"`
	ReadySaveDirectory string `json:"readySaveDirectory"`
}

func testNativeLiveRecipe(t *testing.T, key string, archive bool) {
	if key == "" {
		t.Skip("set the explicit live Egg key to enable isolated acceptance")
	}
	var raw []byte
	if archive {
		recipe, ok := nativearchive.Lookup(key)
		if !ok {
			t.Fatal("unknown native archive recipe")
		}
		raw, _ = json.Marshal(recipe)
	} else {
		recipe, ok := steamgames.Lookup(key)
		if !ok {
			t.Fatal("unknown Steam recipe")
		}
		raw, _ = json.Marshal(recipe)
	}
	var recipe nativeLiveRecipe
	if json.Unmarshal(raw, &recipe) != nil {
		t.Fatal("invalid live recipe metadata")
	}
	id := fmt.Sprintf("egg-live-%d", time.Now().UnixNano())
	t.Log("OWNED_NATIVE_ACCEPTANCE_SERVICE_ID=" + id)
	node := "egg-expansion-test-node"
	// Opt-in retry reuses only a previous disposable test volume, never a service volume.
	if reused := os.Getenv("TYRAVEX_NATIVE_REUSE_TEST_ID"); reused != "" {
		suffix := strings.TrimPrefix(reused, "egg-live-")
		if len(suffix) != 19 || "egg-live-"+suffix != reused {
			t.Fatal("invalid disposable retry ID")
		}
		if _, err := strconv.ParseUint(suffix, 10, 64); err != nil {
			t.Fatal("invalid disposable retry ID")
		}
		raw, err := exec.Command("docker", "volume", "inspect", volumeName(reused)).Output()
		var objects []struct{ Labels map[string]string }
		if err != nil || json.Unmarshal(raw, &objects) != nil || len(objects) != 1 || objects[0].Labels["dev.tyravex.node"] != node || objects[0].Labels["dev.tyravex.service"] != reused {
			t.Fatal("retry volume ownership mismatch")
		}
		if exec.Command("docker", "container", "inspect", containerName(reused)).Run() == nil {
			t.Fatal("previous runtime has not been cleaned up")
		}
		id = reused
		t.Log("REUSED_OWNED_NATIVE_TEST_VOLUME=" + volumeName(id))
	}

	budget, err := strconv.ParseUint(os.Getenv("TYRAVEX_GAME_TEST_DOWNLOAD_BUDGET"), 10, 64)
	if err != nil || budget < 1 {
		t.Fatal("explicit download budget required")
	}
	var mu sync.Mutex
	measured := map[string]uint64{}
	run := func(ctx context.Context, args ...string) (string, error) {
		if len(args) >= 2 && args[0] == "container" && args[1] == "create" {
			return dockerRuntime.NewRuntime().RunManagedCommand(ctx, args...)
		}
		// Low-impact acceptance can require existing images and refuse accidental pulls/builds.
		if os.Getenv("TYRAVEX_NATIVE_TEST_CACHED_IMAGES_ONLY") == "1" && len(args) > 0 {
			// The production manager refreshes pinned images. Offline acceptance instead
			// verifies the same image locally and never invokes the registry.
			if len(args) == 3 && args[0] == "image" && args[1] == "pull" {
				args = []string{"image", "inspect", args[2]}
			} else if args[0] == "pull" || args[0] == "build" || (args[0] == "image" && len(args) > 1 && (args[1] == "pull" || args[1] == "build")) {
				return "", fmt.Errorf("test requires already cached images")
			}
			if len(args) > 1 && args[0] == "container" && (args[1] == "run" || args[1] == "create") {
				args = append(args[:2], append([]string{"--pull", "never"}, args[2:]...)...)
			}
		}
		// Reuse only this task's labeled, read-only download cache; Steam still validates the official files.
		if os.Getenv("TYRAVEX_NATIVE_STEAM_CACHE") == "1" && len(args) > 1 && args[0] == "container" && args[1] == "run" && strings.Contains(strings.Join(args, " "), "+app_update") {
			cache := "tyravex-egg-cache-" + recipe.ID
			label, err := exec.CommandContext(ctx, "docker", "volume", "inspect", "--format", `{{index .Labels "dev.tyravex.task"}}`, cache).Output()
			if err != nil || strings.TrimSpace(string(label)) != "egg-expansion-cache" {
				return "", fmt.Errorf("unverified test cache")
			}
			for i, arg := range args {
				if arg == "--entrypoint" {
					args = append(args[:i], append([]string{"--mount", "type=volume,source=" + cache + ",target=/test-cache,readonly"}, args[i:]...)...)
					break
				}
			}
			args[len(args)-1] = "mkdir -p /app/project; cp -R /test-cache/project/. /app/project/; " + args[len(args)-1]
		}
		if recipe.ID == "rust" && len(args) > 1 && args[0] == "container" && args[1] == "stop" {
			state, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.Running}}", containerName(id)).Output()
			if err != nil || strings.TrimSpace(string(state)) != "false" {
				return "", fmt.Errorf("Rust stop would signal a running process")
			}
		}
		cmd := exec.CommandContext(ctx, "docker", args...)
		var name string
		if len(args) > 1 && args[0] == "container" && args[1] == "run" {
			for i, arg := range args {
				if arg == "--name" && i+1 < len(args) {
					name = args[i+1]
				}
			}
		}
		done := make(chan struct{})
		if name != "" {
			go func() {
				ticker := time.NewTicker(2 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-done:
						return
					case <-ticker.C:
						sampleCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
						sample, e := exec.CommandContext(sampleCtx, "docker", "exec", name, "cat", "/sys/class/net/eth0/statistics/rx_bytes").Output()
						cancel()
						if e != nil {
							continue
						}
						count, e := strconv.ParseUint(strings.TrimSpace(string(sample)), 10, 64)
						if e != nil {
							continue
						}
						mu.Lock()
						if count > measured[name] {
							measured[name] = count
						}
						total := uint64(0)
						for _, v := range measured {
							total += v
						}
						mu.Unlock()
						if total >= budget {
							_ = exec.Command("docker", "rm", "--force", name).Run()
						}
					}
				}
			}()
		}
		output, e := cmd.CombinedOutput()
		if archive && name != "" {
			// Fast 52 MB downloads may complete between samples. Include the installer's verified byte count.
			verifiedTotal := uint64(0)
			for _, line := range strings.Split(string(output), "\n") {
				if strings.HasPrefix(line, "NATIVE_ARCHIVE_DOWNLOAD_BYTES=") {
					n, _ := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(line), "NATIVE_ARCHIVE_DOWNLOAD_BYTES="), 10, 64)
					mu.Lock()
					verifiedTotal += n
					if verifiedTotal > measured[name] {
						measured[name] = verifiedTotal
					}
					mu.Unlock()
				}
			}
		}
		close(done)
		if e != nil {
			t.Logf("Docker operation %s failed: %s", args[0], string(output))
		}
		return string(output), e
	}
	manager, err := NewManager(node, "isolated-test-token", t.TempDir(), run)
	if err != nil {
		t.Fatal(err)
	}
	manager.ConfigureConsoleInput(dockerRuntime.NewRuntime().RunServiceInput)
	if recipe.ID == "rust" {
		manager.workspaceBinary = os.Getenv("TYRAVEX_WORKSPACE_HELPER")
		if !manager.WorkspaceEnabled() {
			t.Fatal("Rust acceptance requires the built workspace helper")
		}
	}
	timeout := 40 * time.Minute
	if !archive {
		reviewed, _ := steamgames.Lookup(key)
		timeout = reviewed.InstallTimeout() + 15*time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if t.Failed() {
			state, _ := exec.CommandContext(cleanup, "docker", "inspect", "--format", "{{json .State}}", containerName(id)).CombinedOutput()
			t.Logf("FAILED_NATIVE_RUNTIME_STATE=%s", state)
			logs, _ := exec.CommandContext(cleanup, "docker", "logs", containerName(id)).CombinedOutput()
			_ = os.WriteFile(os.Getenv("TYRAVEX_GAME_FAILURE_LOG"), logs, 0600)
		}
		for _, kind := range []string{"container", "volume"} {
			// Keep successful disposable data until the corresponding Egg is published.
			if kind == "volume" && os.Getenv("TYRAVEX_NATIVE_RETAIN_TEST_VOLUME") == "1" {
				t.Log("RETAINED_NATIVE_TEST_VOLUME=" + volumeName(id))
				continue
			}
			if kind == "volume" && t.Failed() && os.Getenv("TYRAVEX_NATIVE_RETAIN_FAILED_VOLUME") == "1" {
				t.Log("RETAINED_NATIVE_TEST_VOLUME=" + volumeName(id))
				continue
			}
			name := containerName(id)
			if kind == "volume" {
				name = volumeName(id)
			}
			raw, e := exec.CommandContext(cleanup, "docker", kind, "inspect", name).Output()
			if e != nil {
				continue
			}
			var objects []struct {
				Labels map[string]string
				Config struct{ Labels map[string]string }
			}
			if json.Unmarshal(raw, &objects) != nil || len(objects) != 1 {
				t.Error("cannot verify test resource ownership")
				continue
			}
			labels := objects[0].Labels
			if kind == "container" {
				labels = objects[0].Config.Labels
			}
			if labels["dev.tyravex.service"] != id || labels["dev.tyravex.node"] != node {
				t.Error("test cleanup ownership mismatch")
				continue
			}
			args := []string{kind, "rm"}
			if kind == "container" {
				args = append(args, "--force")
			}
			args = append(args, name)
			if out, e := exec.CommandContext(cleanup, "docker", args...).CombinedOutput(); e != nil {
				t.Errorf("test cleanup failed: %v %s", e, out)
			}
		}
		mu.Lock()
		total := uint64(0)
		for _, v := range measured {
			total += v
		}
		mu.Unlock()
		t.Logf("NATIVE_STEAM_DOWNLOAD_BYTES=%d", total)
	})
	entry := recipe.Binary
	payload := protocol.ServiceInstallPayloadV2{FormatVersion: 2, ServiceID: id, JobID: "job-native-live", NodeID: node, Egg: protocol.ServiceInstallEgg{ID: "egg-test", Key: key, Version: "1.0.0"}, Resources: protocol.ServiceInstallResources{MemoryMB: recipe.MemoryMB, CPUPercent: func() int64 {
		if recipe.ID == "nanolimbo" || recipe.ID == "openmp" || recipe.ID == "luanti" {
			return 25
		}
		return 100
	}(), DiskMB: recipe.DiskMB}, Catalog: protocol.ServiceInstallCatalog{WorkingDirectory: "/app", Install: protocol.ServiceCatalogInstall{Mode: "steamcmd", PackageManager: "none"}, Startup: protocol.ServiceCatalogStartup{Mode: "steam-game", Entrypoint: &entry}}, Project: protocol.ServiceGitProject{Kind: "steam", AppID: recipe.AppID, HostPort: func() int {
		if recipe.PrimaryPortRange != nil {
			return recipe.PrimaryPortRange.Minimum + 1
		}
		if raw := os.Getenv("TYRAVEX_NATIVE_GAME_TEST_PORT"); raw != "" {
			port, err := strconv.Atoi(raw)
			if err != nil || port < 1024 || port > 65520 {
				t.Fatal("invalid explicit test port")
			}
			return port
		}
		return 32170
	}(), HostIP: "127.0.0.1", Subdirectory: "."}, DiskPolicy: "MONITORED_STOP", Variables: []protocol.ServiceInstallVariable{}}
	if archive {
		payload.Project.Kind = "native-game"
		payload.Project.RecipeID = recipe.ID
		payload.Project.AppID = 0
		payload.Catalog.Install.Mode = "native-archive"
		payload.Catalog.Startup.Mode = "native-game"
	}
	payload.Runtime.Image = steamgames.BaseImage
	values := map[string]string{}
	if archive && recipe.ID == "supertuxkart" {
		values["JOIN_PASSWORD"] = "IsolatedStkJoin1234"
	}
	if archive && recipe.ID == "soldat" {
		values["ADMIN_PASSWORD"] = "isolated-soldat-admin-password"
	}
	if recipe.ID == "counter-strike-1-6-vanilla" && os.Getenv("TYRAVEX_REHLDS_LIVE") == "1" {
		profile := "rehlds"
		payload.Catalog.ProfileID = &profile
	}
	if recipe.ID == "rust" && os.Getenv("TYRAVEX_RUST_STAGING_LIVE") == "1" {
		profile := "staging"
		payload.Catalog.ProfileID = &profile
	}
	if recipe.ID == "eco" {
		values["LAN_ONLY"] = "true"
		values["MAX_PLAYERS"] = "4"
		values["JOIN_PASSWORD"] = "IsolatedEcoJoin1234"
	}
	if recipe.ID == "satisfactory" {
		values["ADMIN_PASSWORD"] = "IsolatedSatisfactoryAdmin1234"
		values["JOIN_PASSWORD"] = "IsolatedSatisfactoryJoin1234"
	}
	if recipe.ID == "holdfast-naw" {
		profile := "frontlines"
		payload.Catalog.ProfileID = &profile
		values["JOIN_PASSWORD"] = "IsolatedHoldfastJoin1234"
		values["ADMIN_PASSWORD"] = "IsolatedHoldfastAdmin1234"
	}
	if recipe.ID == "rising-world-unity" {
		values["JOIN_PASSWORD"] = "IsolatedRising1234"
		values["SERVER_MODE"] = "pvp"
	}
	if recipe.ID == "plains-of-pain" {
		values["JOIN_PASSWORD"] = "IsolatedPlains1234"
	}
	if recipe.ID == "humanitz" {
		values["JOIN_PASSWORD"] = "IsolatedHumanitZ1234"
		values["ADMIN_PASSWORD"] = "IsolatedHumanitZAdmin1234"
	}
	if recipe.ID == "renown" {
		values["JOIN_PASSWORD"] = "IsolatedRenown1234"
		values["ADMIN_PASSWORD"] = "IsolatedRenownAdmin1234"
	}
	if recipe.ID == "mordhau" {
		values["JOIN_PASSWORD"] = "IsolatedMordhau1234"
		values["ADMIN_PASSWORD"] = "IsolatedMordhauAdmin1234"
	}
	if recipe.ID == "longvinter" {
		values["JOIN_PASSWORD"] = "IsolatedLongvinter1234"
	}
	if recipe.ID == "powernukkitx" {
		values["ACCEPT_LICENSE"] = "true"
	}
	if recipe.ID == "jc3mp" {
		values["JOIN_PASSWORD"] = "isolated-jc3mp-1234"
	}
	if recipe.ID == "neverwinter-nights-ee" {
		values["MODULE_NAME"] = "tyravex_test"
		values["JOIN_PASSWORD"] = "IsolatedNwnJoin1234"
	}
	if recipe.ID == "openrct2" {
		values["JOIN_PASSWORD"] = "isolated-openrct2-1234"
	}
	if recipe.ID == "openra" {
		values["JOIN_PASSWORD"] = "isolated-openra-1234"
		if mod := os.Getenv("TYRAVEX_OPENRA_TEST_MOD"); mod != "" {
			values["GAME_MOD"] = mod
		}
	}
	// Exercise reviewed factories through the real payload, never through an executable config script.
	if recipe.ID == "quake-live" && os.Getenv("TYRAVEX_QUAKE_LIVE_TEST_FACTORY") != "" {
		values["FACTORY"] = os.Getenv("TYRAVEX_QUAKE_LIVE_TEST_FACTORY")
	}
	if recipe.ID == "assetto-server" {
		values["TRACK_NAME"] = "fixture"
		if mode := os.Getenv("TYRAVEX_ASSETTO_TEST_MODE"); mode != "" {
			values["ASSETTO_MODE"] = mode
		}
	}
	if recipe.ID == "dmp" {
		if mode := os.Getenv("TYRAVEX_DMP_TEST_GAME_MODE"); mode != "" {
			values["GAME_MODE"] = mode
		}
		t.Log("DMP_ACCEPTANCE_GAME_MODE=" + values["GAME_MODE"])
	}
	if recipe.ID == "left-4-dead-2" && os.Getenv("TYRAVEX_L4D2_TEST_MODE") != "" {
		values["GAME_MODE"] = os.Getenv("TYRAVEX_L4D2_TEST_MODE")
	}
	if recipe.ID == "multi-theft-auto" {
		values["SERVER_PASSWORD"] = "isolated-dummy-mta-password"
	}
	if recipe.ID == "rimworld-together" {
		values["JOIN_PASSWORD"] = "isolated-dummy-rwt-password"
	}
	if recipe.ID == "project-zomboid" {
		values["ADMIN_PASSWORD"] = "isolated-dummy-password"
	}
	for _, field := range recipe.Variables {
		payload.Variables = append(payload.Variables, protocol.ServiceInstallVariable{Key: field.Name, Required: false})
	}
	if archive && recipe.ID == "impostor" {
		payload.Project.AdvertisedIP = "127.0.0.1"
	}
	if archive && recipe.ID == "ddnet" {
		values["RCON_PASSWORD"] = "tyravex-isolated-dummy-rcon"
	}
	if os.Getenv("TYRAVEX_NATIVE_REUSE_TEST_ID") != "" {
		// The earlier real Install completed before test-artifact copying was interrupted.
		// Explicit test-only reconstruction must not weaken production volume reconciliation.
		if archive {
			t.Fatal("archive retry is not supported by this acceptance path")
		}
		if err := protocol.ValidateServiceInstallPayloadV2(payload); err != nil {
			t.Fatal(err)
		}
		if err := validateDedicatedGame(payload, values, true); err != nil {
			t.Fatal(err)
		}
		fingerprint := "isolated-owned-volume-acceptance"
		state := State{ServiceID: id, NodeID: node, Fingerprint: fingerprint, Image: payload.Runtime.Image, DiskMB: payload.Resources.DiskMB, Configuration: &payload, Ready: true, Prepared: true}
		if err := manager.setState(state); err != nil {
			t.Fatal(err)
		}
		if err := manager.installDedicatedGame(ctx, payload, values); err != nil {
			t.Fatalf("official depot revalidation failed: %v", err)
		}
		if err := manager.createRuntime(ctx, payload, values, fingerprint); err != nil {
			t.Fatalf("current runtime creation failed: %v", err)
		}
	} else if err := manager.Install(ctx, payload, values); err != nil {
		t.Fatalf("actual installation failed: %v", err)
	}

	if os.Getenv("TYRAVEX_NATIVE_STEAM_SAVE_CACHE") == "1" {
		saveNativeLiveCache(t, ctx, id, node, recipe.ID)
	}
	if archive && recipe.ID == "neverwinter-nights-ee" {
		prepareNWNTestModule(t, ctx, id)
	}
	if archive && recipe.ID == "assetto-server" {
		prepareAssettoTestContent(t, ctx, id)
	}
	if recipe.ID == "counter-strike-1-6-vanilla" && os.Getenv("TYRAVEX_REHLDS_LIVE") == "1" {
		prepareReHLDSTestContent(t, ctx, id)
	}
	if recipe.ID == "svencoop" {
		prepareSvenCoopTestContent(t, ctx, id)
	}
	if archive && recipe.ID == "nzp" {
		prepareNZPTestContent(t, ctx, id)
	}
	if archive && recipe.ID == "soldat" {
		prepareSoldatTestContent(t, ctx, id)
	}
	if !archive && recipe.ID == "solace-crafting" {
		prepareSolaceTestContent(t, ctx, id)
	}
	if archive && recipe.ID == "tachyon" {
		prepareTachyonTestContent(t, ctx, id)
	}
	if archive && recipe.ID == "ragecoop" {
		prepareRageCoopTestContent(t, ctx, id)
	}
	if archive && recipe.ID == "teeworlds" {
		prepareTeeworldsTestContent(t, ctx, id)
	}
	if archive && recipe.ID == "supertuxkart" {
		prepareSuperTuxKartTestContent(t, ctx, id)
	}
	if archive && recipe.ID == "srb2" {
		prepareSRB2TestContent(t, ctx, id)
	}
	// A server that immediately exceeds its advertised disk minimum is not installable support.
	if err := manager.checkDisk(ctx, id); err != nil {
		t.Fatalf("installed volume exceeds the reviewed minimum or cannot be measured: %v", err)
	}
	if err := manager.observeStart(ctx, id); err != nil {
		output, _ := run(ctx, "logs", "--tail", "100", containerName(id))
		t.Fatalf("actual start failed: %v\n%s", err, output)
	}
	waitReady := func() {
		// Restrict logs to this start, so an earlier successful boot cannot satisfy restart acceptance.
		started, err := run(ctx, "container", "inspect", "--format", "{{.State.StartedAt}}", containerName(id))
		if err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(10 * time.Minute)
		for time.Now().Before(deadline) {
			output, _ := run(ctx, "logs", "--since", strings.TrimSpace(started), "--tail", "200", containerName(id))
			if archive && recipe.ID == "ddnet" && strings.Contains(output, "tyravex-isolated-dummy-rcon") {
				t.Fatal("RCON credential leaked to game logs")
			}
			ready := recipe.ReadyPattern != "" && strings.Contains(output, recipe.ReadyPattern)
			if archive && recipe.ID == "neverwinter-nights-ee" {
				ready = ready || strings.Contains(output, "Server: Saved game loaded")
			}
			if !archive && recipe.ID == "nuclear-option" {
				ready = ready && strings.Contains(output, "Steam Game Server logged on successfully.")
			}
			if archive && recipe.ID == "gtac" {
				probe := `import http.client,sys
try:
 c=http.client.HTTPConnection('127.0.0.1',int(sys.argv[1]),timeout=1);c.request('GET','/tyravex-acceptance-missing');r=c.getresponse();print('GTAC_READY' if r.status in (200,400,403,404) else 'WAIT');c.close()
except Exception:print('WAIT')
`
				result, e := run(ctx, "exec", containerName(id), "python3", "-c", probe, strconv.Itoa(payload.Project.HostPort))
				ready = e == nil && strings.TrimSpace(result) == "GTAC_READY"
			}

			// The current JC3MP build opens its Steam query socket but does not
			// answer standard A2S_INFO in isolated acceptance. Require its real
			// Steam connection and native HTTP package listener instead.
			if !archive && recipe.ID == "jc3mp" {
				ready = ready && strings.Contains(output, "Connected to Steam successfully")
				probe := `import urllib.request,urllib.error,sys
try:
 with urllib.request.urlopen('http://127.0.0.1:'+sys.argv[1]+'/',timeout=2) as response:print('JC3MP_HTTP_READY' if response.status==200 else 'WAIT')
except urllib.error.HTTPError as error:print('JC3MP_HTTP_READY' if error.code==404 else 'WAIT')
except Exception:print('WAIT')
`
				result, err := run(ctx, "exec", containerName(id), "python3", "-c", probe, strconv.Itoa(payload.Project.HostPort+3))
				ready = ready && err == nil && strings.TrimSpace(result) == "JC3MP_HTTP_READY"
			}
			if !archive && recipe.ID == "rising-world-unity" {
				probe := `import json,sys,urllib.request
try:
 with urllib.request.urlopen('http://127.0.0.1:'+str(int(sys.argv[1])-1)+'/',timeout=2) as response:
  info=json.loads(response.read(65536));assert response.status==200 and info['port']==int(sys.argv[1]) and info['name']=='Tyravex Rising World' and not info['legacy']
 print('RISING_HTTP_READY')
except Exception:print('WAIT')
`
				result, err := run(ctx, "exec", containerName(id), "python3", "-c", probe, strconv.Itoa(payload.Project.HostPort))
				ready = ready && err == nil && strings.TrimSpace(result) == "RISING_HTTP_READY"
			}

			if !archive && recipe.ID == "eco" {
				probe := `import http.client,json,sys
try:
 p=int(sys.argv[1]);c=http.client.HTTPConnection('127.0.0.1',p+1,timeout=2);c.request('GET','/info');r=c.getresponse();data=json.loads(r.read(1048576));c.close();assert r.status==200 and data['Description']=='Tyravex Eco' and data['WebPort']==p+1 and data['HasPassword'] and data['OnlinePlayers']==0 and isinstance(data['Version'],str) and data['Version']
 print('ECO_HTTP_READY')
except Exception:print('WAIT')
`
				result, e := run(ctx, "exec", containerName(id), "python3", "-B", "-c", probe, strconv.Itoa(payload.Project.HostPort))
				ready = ready && e == nil && strings.TrimSpace(result) == "ECO_HTTP_READY"
			}
			if recipe.ReadyProbe == "a2s" {
				queryPort := payload.Project.HostPort
				for _, binding := range recipe.Ports {
					if binding.Purpose == "query" {
						queryPort += binding.HostOffset
						break
					}
				}
				// Query this test container's own UDP endpoint; a valid response proves application readiness.
				probe := `import socket,sys
query=bytes([255,255,255,255,84])+b'Source Engine Query'+bytes([0])
try:
 with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as channel:
  channel.settimeout(1)
  endpoint=(socket.gethostbyname(socket.gethostname()) if len(sys.argv)>2 and sys.argv[2] in ('black-mesa','garrys-mod','left-4-dead-2','left-4-dead') else '127.0.0.1',int(sys.argv[1]))
  channel.sendto(query,endpoint);data,_=channel.recvfrom(65535)
  if data[:5]==bytes([255,255,255,255,65]):
   channel.sendto(query+data[5:9],endpoint);data,_=channel.recvfrom(65535)
  assert data[:5]==bytes([255,255,255,255,73]) and len(data[6:].split(bytes([0]),4))==5
  print('A2S_READY')
except Exception:print('WAIT')
`
				state, err := run(ctx, "exec", containerName(id), "python3", "-c", probe, strconv.Itoa(queryPort), recipe.ID)
				ready = err == nil && strings.TrimSpace(state) == "A2S_READY"
			}

			if recipe.ReadySaveDirectory != "" {
				scan := "import pathlib; base=pathlib.Path('/app/project').resolve(); p=(base/" + strconv.Quote(recipe.ReadySaveDirectory) + ").resolve(); print(p.is_relative_to(base) and p.is_dir() and any(f.is_file() and not f.is_symlink() and f.stat().st_size>0 for f in p.rglob('*')))"
				state, _ := run(ctx, "exec", containerName(id), "python3", "-c", scan)
				ready = strings.TrimSpace(state) == "True"
			}
			if ready {
				// Query listeners may start before the game socket. Both must be ready in this start.
				targets := []struct {
					Protocol string `json:"protocol"`
					Port     int    `json:"port"`
				}{}
				for _, binding := range recipe.Ports {
					// The empty Unity world opens UDP gameplay and HTTP query; game TCP is peer-driven.
					if !archive && recipe.ID == "rising-world-unity" && binding.Purpose == "game" && binding.Protocol == "tcp" {
						continue
					}
					// Nuclear Option exposes its query socket while waiting for players;
					// require that real socket and Steam readiness, without claiming a player join.
					if !archive && recipe.ID == "nuclear-option" && binding.Purpose == "game" {
						continue
					}
					// NetherNet allocates UDP peers on demand; an empty world exposes
					// TCP signalling. Test its real listener, then verify fixed UDP
					// configuration separately; client media remains a deployment check.
					if recipe.ID == "powernukkitx" && binding.Protocol == "udp" {
						continue
					}
					// OHD's stock SteamNetDriver negotiates gameplay transport through Steam.
					// The native A2S socket is observable on an empty server; verify that
					// socket here, and game-port allocation separately in the OHD check.
					// A LAN socket-only fallback disables A2S and is not this profile.
					if !archive && recipe.ID == "operation-harsh-doorstop" && binding.Purpose == "game" {
						continue
					}
					if binding.Purpose == "game" || (!archive && (recipe.ID == "operation-harsh-doorstop" || recipe.ID == "nuclear-option") && binding.Purpose == "query") {
						targets = append(targets, struct {
							Protocol string `json:"protocol"`
							Port     int    `json:"port"`
						}{binding.Protocol, payload.Project.HostPort + binding.HostOffset})
					}
				}
				encoded, err := json.Marshal(targets)
				if err != nil {
					t.Fatal(err)
				}
				// Every gameplay transport must really listen; Docker publication alone is insufficient.
				probe := `import pathlib,json,sys
targets=json.loads(sys.argv[1])
def bound(target):
 data=''.join(pathlib.Path('/proc/net/'+target['protocol']+suffix).read_text() for suffix in ['', '6'])
 return any(int(row.split()[1].split(':')[1],16)==target['port'] for row in data.splitlines() if row.strip() and row.split()[0]!='sl')
print('GAME_READY' if targets and all(bound(target) for target in targets) else 'WAIT')
`
				output, err := run(ctx, "exec", containerName(id), "python3", "-c", probe, string(encoded))
				if err == nil && strings.TrimSpace(output) == "GAME_READY" {
					return
				}
			}
			running, _ := run(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
			if strings.TrimSpace(running) != "true" {
				t.Fatalf("server exited before readiness: %s", output)
			}
			time.Sleep(2 * time.Second)
		}
		output, _ := run(ctx, "logs", "--tail", "100", containerName(id))
		t.Fatalf("native server readiness timeout: %s", output)
	}
	waitReady()
	if recipe.ID == "rust" {
		verifyRustApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if recipe.ID == "necesse" {
		verifyNecesseApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if recipe.ID == "project-zomboid" {
		verifyProjectZomboidApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if recipe.ID == "garrys-mod" {
		verifyGarrysModApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if recipe.ID == "left-4-dead-2" {
		verifyLeft4Dead2Application(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if recipe.ID == "left-4-dead" {
		verifyLeft4DeadApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if recipe.ID == "no-more-room-in-hell" {
		verifyNMRIHApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if recipe.ID == "quake-live" {
		verifyQuakeLiveApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "impostor" {
		verifyImpostorApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "limbo" {
		verifyLimboApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "nanolimbo" {
		verifyNanoLimboApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "openmp" {
		verifyOpenMPApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "luanti" {
		verifyLuantiApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "sauerbraten" {
		verifySauerbratenApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "insurgency-sandstorm" {
		verifySandstormApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "operation-harsh-doorstop" {
		verifyOHDApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "puck" {
		verifyPuckApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "jc3mp" {
		verifyJC3MPApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "lac-online" {
		verifyLACOnlineApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "neverwinter-nights-ee" {
		verifyNWNApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "clusterio" {
		verifyClusterioApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "dmp" {
		verifyDMPApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "nzp" {
		verifyNZPApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "soldat" {
		verifySoldatApplication(t, ctx, id, payload.Project.HostPort)
	}
	if !archive && recipe.ID == "solace-crafting" {
		verifySolaceApplication(t, ctx, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "tachyon" {
		verifyTachyonApplication(t, ctx, manager, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "ragecoop" {
		verifyRageCoopApplication(t, ctx, manager, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "teeworlds" {
		verifyTeeworldsApplication(t, ctx, manager, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "supertuxkart" {
		verifySuperTuxKartApplication(t, ctx, manager, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "srb2" {
		verifySRB2Application(t, ctx, manager, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "assetto-server" {
		verifyAssettoApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if recipe.ID == "counter-strike-1-6-vanilla" && os.Getenv("TYRAVEX_REHLDS_LIVE") == "1" {
		verifyReHLDSApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if recipe.ID == "svencoop" {
		verifySvenCoopApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "nuclear-option" {
		verifyNuclearOptionApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "longvinter" {
		verifyLongvinterApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "mordhau" {
		verifyMordhauApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "renown" {
		verifyRenownApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "humanitz" {
		verifyHumanitzApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "plains-of-pain" {
		verifyPlainsOfPainApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "rising-world-unity" {
		verifyRisingWorldApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "holdfast-naw" {
		verifyHoldfastApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "satisfactory" {
		verifySatisfactoryApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if !archive && recipe.ID == "eco" {
		verifyEcoApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "clone-hero" {
		verifyCloneHeroApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "mcgalaxy" {
		verifyMCGalaxyApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "openrct2" {
		verifyOpenRCT2Application(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "openra" {
		verifyOpenRAApplication(t, ctx, id, payload.Project.HostPort, values["GAME_MOD"], false)
	}
	if archive && recipe.ID == "powernukkitx" {
		verifyPowerNukkitXApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "rimworld-together" {
		verifyRimWorldTogetherApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "multi-theft-auto" {
		verifyMTAApplication(t, ctx, manager, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "mindustry" {
		verifyMindustryApplication(t, ctx, manager, id, false)
	}
	if archive && recipe.ID == "gtac" {
		verifyGTACApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "cs2d" {
		verifyCS2DApplication(t, ctx, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "beammp" {
		verifyBeamMPConfiguration(t, ctx, id, payload.Project.HostPort, false)
	}
	if archive && recipe.ID == "cuberite" {
		verifyCuberiteStatus(t, ctx, id, payload.Project.HostPort)
	}
	ports, verified, _ := manager.inspectRuntimeNetwork(ctx, id)
	if !verified || len(ports) != len(recipe.Ports) {
		t.Fatalf("port inspection failed: %v", ports)
	}
	for _, port := range ports {
		if !port.BindMatches || port.ContainerPort != port.HostPort {
			t.Fatalf("incorrect port publication: %+v", port)
		}
	}
	if err := manager.Stop(ctx, id); err != nil {
		t.Fatalf("graceful stop failed: %v", err)
	}
	if recipe.ID == "rust" {
		verifyRustNormalExit(t, ctx, id)
	}
	if recipe.ID == "necesse" {
		verifyNecesseNormalExit(t, ctx, manager, id)
	}
	if recipe.ID == "project-zomboid" {
		verifyProjectZomboidNormalExit(t, ctx, id)
	}
	if recipe.ID == "garrys-mod" {
		verifyGarrysModNormalExit(t, ctx, id)
	}
	if recipe.ID == "left-4-dead-2" {
		verifyLeft4Dead2NormalExit(t, ctx, id)
	}
	if recipe.ID == "left-4-dead" {
		verifyLeft4DeadNormalExit(t, ctx, id)
	}
	if recipe.ID == "no-more-room-in-hell" {
		verifyNMRIHNormalExit(t, ctx, id)
	}
	if recipe.ID == "quake-live" {
		verifyQuakeLiveNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "nanolimbo" {
		verifyNanoLimboNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "openmp" {
		verifyOpenMPNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "luanti" {
		verifyLuantiNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "sauerbraten" {
		verifySauerbratenNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "insurgency-sandstorm" {
		verifySandstormNormalExit(t, ctx, id)
		prepareSandstormOwnerRestart(t, ctx, id)
	}
	if !archive && recipe.ID == "operation-harsh-doorstop" {
		verifyOHDNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "puck" {
		verifyPuckNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "jc3mp" {
		verifyJC3MPNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "lac-online" {
		verifyLACOnlineNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "neverwinter-nights-ee" {
		verifyNWNNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "clusterio" {
		verifyClusterioNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "dmp" {
		verifyDMPNormalExit(t, ctx, id, false)
	}
	if archive && recipe.ID == "nzp" {
		verifyNZPNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "soldat" {
		verifySoldatNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "solace-crafting" {
		verifySolaceNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "tachyon" {
		verifyTachyonNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "ragecoop" {
		verifyRageCoopNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "teeworlds" {
		verifyTeeworldsNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "supertuxkart" {
		verifySuperTuxKartNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "srb2" {
		verifySRB2NormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "assetto-server" {
		verifyAssettoNormalExit(t, ctx, id)
	}
	if recipe.ID == "counter-strike-1-6-vanilla" && os.Getenv("TYRAVEX_REHLDS_LIVE") == "1" {
		verifyReHLDSNormalExit(t, ctx, id)
	}
	if recipe.ID == "svencoop" {
		verifySvenCoopNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "nuclear-option" {
		verifyNuclearOptionNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "longvinter" {
		verifyLongvinterNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "mordhau" {
		verifyMordhauNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "renown" {
		verifyRenownNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "humanitz" {
		verifyHumanitzNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "plains-of-pain" {
		verifyPlainsOfPainNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "rising-world-unity" {
		verifyRisingWorldNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "holdfast-naw" {
		verifyHoldfastNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "satisfactory" {
		verifySatisfactoryNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "eco" {
		verifyEcoNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "clone-hero" {
		verifyCloneHeroNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "mcgalaxy" {
		verifyMCGalaxyNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "openrct2" {
		verifyOpenRCT2NormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "openra" {
		verifyOpenRANormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "powernukkitx" {
		verifyPowerNukkitXNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "rimworld-together" {
		verifyRimWorldTogetherNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "multi-theft-auto" {
		verifyMTANormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "cuberite" {
		verifyCuberiteSavedWorld(t, ctx, id)
	}
	if !archive && recipe.ID == "solace-crafting" {
		if err := manager.Install(ctx, payload, values); err != nil {
			t.Fatalf("SOLACE identified reinstall failed: %v", err)
		}
		t.Log("SOLACE_IDENTIFIED_REINSTALL_OK")
	}
	if archive && recipe.ID == "tachyon" {
		if err := manager.Install(ctx, payload, values); err != nil {
			t.Fatalf("TACHYON identified reinstall failed: %v", err)
		}
		t.Log("TACHYON_IDENTIFIED_REINSTALL_OK")
	}
	if archive && recipe.ID == "ragecoop" {
		if err := manager.Install(ctx, payload, values); err != nil {
			t.Fatalf("RAGECOOP identified reinstall failed: %v", err)
		}
		t.Log("RAGECOOP_IDENTIFIED_REINSTALL_OK")
	}
	if archive && recipe.ID == "teeworlds" {
		if err := manager.Install(ctx, payload, values); err != nil {
			t.Fatalf("Teeworlds identified reinstall failed: %v", err)
		}
		t.Log("TEEWORLDS_IDENTIFIED_REINSTALL_OK")
	}
	if archive && recipe.ID == "supertuxkart" {
		if err := manager.Install(ctx, payload, values); err != nil {
			t.Fatalf("STK identified reinstall failed: %v", err)
		}
		t.Log("SUPERTUXKART_IDENTIFIED_REINSTALL_OK")
	}
	if recipe.ID == "svencoop" {
		// Reinstall the real compiled fixture after a normal stop, then prove owner data survives.
		if err := manager.Install(ctx, payload, values); err != nil {
			t.Fatalf("Sven Co-op identified reinstall failed: %v", err)
		}
		t.Log("SVENCOOP_IDENTIFIED_REINSTALL_OK")
	}
	if err := manager.observeStart(ctx, id); err != nil {
		output, _ := run(ctx, "logs", "--tail", "100", containerName(id))
		t.Fatalf("restart after stop failed: %v\n%s", err, output)
	}
	waitReady()
	if recipe.ID == "rust" {
		verifyRustApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if recipe.ID == "necesse" {
		verifyNecesseApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if recipe.ID == "project-zomboid" {
		verifyProjectZomboidApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if recipe.ID == "garrys-mod" {
		verifyGarrysModApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if recipe.ID == "left-4-dead-2" {
		verifyLeft4Dead2Application(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if recipe.ID == "left-4-dead" {
		verifyLeft4DeadApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if recipe.ID == "no-more-room-in-hell" {
		verifyNMRIHApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if recipe.ID == "quake-live" {
		verifyQuakeLiveApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "impostor" {
		verifyImpostorApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "limbo" {
		verifyLimboApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "nanolimbo" {
		verifyNanoLimboApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "openmp" {
		verifyOpenMPApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "luanti" {
		verifyLuantiApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "sauerbraten" {
		verifySauerbratenApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "insurgency-sandstorm" {
		verifySandstormApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "operation-harsh-doorstop" {
		verifyOHDApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "puck" {
		verifyPuckApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "jc3mp" {
		verifyJC3MPApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "lac-online" {
		verifyLACOnlineApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "neverwinter-nights-ee" {
		verifyNWNApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "clusterio" {
		verifyClusterioApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "dmp" {
		verifyDMPApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "nzp" {
		verifyNZPApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "soldat" {
		verifySoldatApplication(t, ctx, id, payload.Project.HostPort)
	}
	if !archive && recipe.ID == "solace-crafting" {
		verifySolaceApplication(t, ctx, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "tachyon" {
		verifyTachyonApplication(t, ctx, manager, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "ragecoop" {
		verifyRageCoopApplication(t, ctx, manager, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "teeworlds" {
		verifyTeeworldsApplication(t, ctx, manager, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "supertuxkart" {
		verifySuperTuxKartApplication(t, ctx, manager, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "srb2" {
		verifySRB2Application(t, ctx, manager, id, payload.Project.HostPort)
	}
	if archive && recipe.ID == "assetto-server" {
		verifyAssettoApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if recipe.ID == "counter-strike-1-6-vanilla" && os.Getenv("TYRAVEX_REHLDS_LIVE") == "1" {
		verifyReHLDSApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if recipe.ID == "svencoop" {
		verifySvenCoopApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "nuclear-option" {
		verifyNuclearOptionApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "longvinter" {
		verifyLongvinterApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "mordhau" {
		verifyMordhauApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "renown" {
		verifyRenownApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "humanitz" {
		verifyHumanitzApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "plains-of-pain" {
		verifyPlainsOfPainApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "rising-world-unity" {
		verifyRisingWorldApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "holdfast-naw" {
		verifyHoldfastApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "satisfactory" {
		verifySatisfactoryApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if !archive && recipe.ID == "eco" {
		verifyEcoApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "clone-hero" {
		verifyCloneHeroApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "mcgalaxy" {
		verifyMCGalaxyApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "openrct2" {
		verifyOpenRCT2Application(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "openra" {
		verifyOpenRAApplication(t, ctx, id, payload.Project.HostPort, values["GAME_MOD"], true)
	}
	if archive && recipe.ID == "powernukkitx" {
		verifyPowerNukkitXApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "rimworld-together" {
		verifyRimWorldTogetherApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "multi-theft-auto" {
		verifyMTAApplication(t, ctx, manager, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "mindustry" {
		verifyMindustryApplication(t, ctx, manager, id, true)
	}
	if archive && recipe.ID == "gtac" {
		verifyGTACApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "cs2d" {
		verifyCS2DApplication(t, ctx, id, payload.Project.HostPort, true)
	}
	if archive && recipe.ID == "beammp" {
		verifyBeamMPConfiguration(t, ctx, id, payload.Project.HostPort, true)
	}
	if err := manager.Stop(ctx, id); err != nil {
		t.Fatalf("final graceful stop failed: %v", err)
	}
	if recipe.ID == "rust" {
		verifyRustNormalExit(t, ctx, id)
	}
	if recipe.ID == "necesse" {
		verifyNecesseNormalExit(t, ctx, manager, id)
	}
	if recipe.ID == "project-zomboid" {
		verifyProjectZomboidNormalExit(t, ctx, id)
	}
	if recipe.ID == "garrys-mod" {
		verifyGarrysModNormalExit(t, ctx, id)
	}
	if recipe.ID == "left-4-dead-2" {
		verifyLeft4Dead2NormalExit(t, ctx, id)
	}
	if recipe.ID == "left-4-dead" {
		verifyLeft4DeadNormalExit(t, ctx, id)
	}
	if recipe.ID == "no-more-room-in-hell" {
		verifyNMRIHNormalExit(t, ctx, id)
	}
	if recipe.ID == "quake-live" {
		verifyQuakeLiveNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "nanolimbo" {
		verifyNanoLimboNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "openmp" {
		verifyOpenMPNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "luanti" {
		verifyLuantiNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "sauerbraten" {
		verifySauerbratenNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "insurgency-sandstorm" {
		verifySandstormNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "operation-harsh-doorstop" {
		verifyOHDNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "puck" {
		verifyPuckNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "jc3mp" {
		verifyJC3MPNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "lac-online" {
		verifyLACOnlineNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "neverwinter-nights-ee" {
		verifyNWNNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "clusterio" {
		verifyClusterioNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "dmp" {
		verifyDMPNormalExit(t, ctx, id, true)
	}
	if archive && recipe.ID == "nzp" {
		verifyNZPNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "soldat" {
		verifySoldatNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "solace-crafting" {
		verifySolaceNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "tachyon" {
		verifyTachyonNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "ragecoop" {
		verifyRageCoopNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "teeworlds" {
		verifyTeeworldsNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "supertuxkart" {
		verifySuperTuxKartNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "srb2" {
		verifySRB2NormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "assetto-server" {
		verifyAssettoNormalExit(t, ctx, id)
	}
	if recipe.ID == "counter-strike-1-6-vanilla" && os.Getenv("TYRAVEX_REHLDS_LIVE") == "1" {
		verifyReHLDSNormalExit(t, ctx, id)
	}
	if recipe.ID == "svencoop" {
		verifySvenCoopNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "nuclear-option" {
		verifyNuclearOptionNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "longvinter" {
		verifyLongvinterNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "mordhau" {
		verifyMordhauNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "renown" {
		verifyRenownNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "humanitz" {
		verifyHumanitzNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "plains-of-pain" {
		verifyPlainsOfPainNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "rising-world-unity" {
		verifyRisingWorldNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "holdfast-naw" {
		verifyHoldfastNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "satisfactory" {
		verifySatisfactoryNormalExit(t, ctx, id)
	}
	if !archive && recipe.ID == "eco" {
		verifyEcoNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "clone-hero" {
		verifyCloneHeroNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "mcgalaxy" {
		verifyMCGalaxyNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "openrct2" {
		verifyOpenRCT2NormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "openra" {
		verifyOpenRANormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "powernukkitx" {
		verifyPowerNukkitXNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "rimworld-together" {
		verifyRimWorldTogetherNormalExit(t, ctx, id)
	}
	if archive && recipe.ID == "multi-theft-auto" {
		verifyMTANormalExit(t, ctx, id)
	}
	if recipe.ID == "rust" {
		verifyRustScheduledWipe(t, ctx, manager, id)
	}
	if !archive && recipe.ID == "renown" {
		if err := manager.observeStart(ctx, id); err != nil {
			t.Fatal("early-stop test start failed")
		}
		time.Sleep(2 * time.Second)
		if err := manager.Stop(ctx, id); err != nil {
			t.Fatal("early stop did not complete gracefully")
		}
		verifyRenownNormalExit(t, ctx, id)
		t.Log("RENOWN_EARLY_STOP_DEFERRED_CLEANUP_OK")
	}

	if archive {
		t.Log("NATIVE_ARCHIVE_LIVE_OK " + recipe.ID)
	} else {
		t.Log("NATIVE_STEAM_LIVE_OK " + recipe.ID)
	}
}

// Keep only this isolated test's validated download, before runtime acceptance can fail.
func saveNativeLiveCache(t *testing.T, ctx context.Context, id, node, recipeID string) {
	t.Helper()
	raw, err := exec.CommandContext(ctx, "docker", "volume", "inspect", volumeName(id)).Output()
	if err != nil {
		t.Fatal(err)
	}
	var volumes []struct{ Labels map[string]string }
	if json.Unmarshal(raw, &volumes) != nil || len(volumes) != 1 || volumes[0].Labels["dev.tyravex.node"] != node || volumes[0].Labels["dev.tyravex.service"] != id {
		t.Fatal("cache source ownership mismatch")
	}
	cache := "tyravex-egg-cache-" + recipeID
	if existing, err := exec.CommandContext(ctx, "docker", "volume", "inspect", cache).Output(); err == nil {
		var objects []struct{ Labels map[string]string }
		if json.Unmarshal(existing, &objects) != nil || len(objects) != 1 || objects[0].Labels["dev.tyravex.task"] != "egg-expansion-cache" {
			t.Fatal("cache destination ownership mismatch")
		}
	}
	if out, err := exec.CommandContext(ctx, "docker", "volume", "create", "--label", "dev.tyravex.task=egg-expansion-cache", cache).CombinedOutput(); err != nil {
		t.Fatalf("create owned cache: %v %s", err, out)
	}
	args := []string{"run", "--rm", "--label", "dev.tyravex.node=" + node, "--label", "dev.tyravex.service=" + id, "--network", "none", "--memory", "2g", "--memory-swap", "2g", "--pids-limit", "32", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--user", "0:0", "--mount", "type=volume,source=" + volumeName(id) + ",target=/source,readonly", "--mount", "type=volume,source=" + cache + ",target=/cache", "--entrypoint", "sh", steamgames.RuntimeImage, "-c", "rm -rf /cache/project; mkdir -p /cache/project; cp -R /source/project/. /cache/project/"}
	if out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput(); err != nil {
		t.Fatalf("copy owned cache: %v %s", err, out)
	}
	t.Log("OWNED_NATIVE_DOWNLOAD_CACHE=" + cache)
}
