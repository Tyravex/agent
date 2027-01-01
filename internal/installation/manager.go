package installation

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Tyravex/agent/internal/games/hytale"
	"github.com/Tyravex/agent/internal/games/nativearchive"
	"github.com/Tyravex/agent/internal/games/sevendaystodie"
	"github.com/Tyravex/agent/internal/games/steamgames"
	"github.com/Tyravex/agent/internal/steamcmd"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type CommandRunner func(context.Context, ...string) (string, error)
type Manager struct {
	transferReaders       map[string]int
	nodeID                string
	token                 string
	workspaceRun          CommandRunner
	consoleInput          func(context.Context, string, string) error
	workspaceBinary       string
	backupProvider        string
	backupResticBinary    string
	run                   CommandRunner
	store                 *stateStore
	gitImage              string
	scannerImage          string
	mu                    sync.Mutex
	states                map[string]State
	active                map[string]context.CancelFunc
	settleInterval        time.Duration
	metricsMu             sync.Mutex
	sampleMu              sync.Mutex
	metricSamples         map[string]metricSample
	metricGenerations     map[string]uint64
	minecraftPresentation minecraftPublicStatusCache
}

func NewManager(nodeID, token, directory string, run CommandRunner) (*Manager, error) {
	if !safeServiceID.MatchString(nodeID) || token == "" || run == nil {
		return nil, errors.New("invalid installation manager configuration")
	}
	store, err := newStateStore(directory)
	if err != nil {
		return nil, err
	}
	states, err := store.loadAll(nodeID)
	if err != nil {
		return nil, err
	}
	return &Manager{nodeID: nodeID, token: token, run: run, workspaceRun: run, workspaceBinary: defaultWorkspaceBinary(), store: store, states: states, active: make(map[string]context.CancelFunc), gitImage: "alpine/git:latest", scannerImage: "busybox:1.37", settleInterval: time.Second}, nil
}
func containerName(id string) string { return "tyravex-" + id }
func volumeName(id string) string    { return "tyravex-data-" + id }
func (m *Manager) command(ctx context.Context, args ...string) (string, error) {
	started := time.Now()
	defer recordDockerTime(ctx, started)
	output, err := m.run(ctx, args...)
	if err != nil {
		return "", errors.New("managed Docker operation failed")
	}
	return output, nil
}
func (m *Manager) labels(id string) []string {
	return []string{"--label", "dev.tyravex.managed=true", "--label", "dev.tyravex.service=" + id, "--label", "dev.tyravex.node=" + m.nodeID}
}
func (m *Manager) common(id string, resources protocol.ServiceInstallResources) []string {
	args := m.labels(id)
	return append(args, "--memory", strconv.FormatInt(resources.MemoryMB, 10)+"m", "--memory-swap", strconv.FormatInt(resources.MemoryMB, 10)+"m", "--cpus", strconv.FormatFloat(float64(resources.CPUPercent)/100, 'f', 2, 64), "--pids-limit", "256", "--security-opt", "no-new-privileges:true", "--cap-drop", "ALL", "--read-only", "--tmpfs", "/tmp:rw,nosuid,nodev,size=64m", "--log-opt", "max-size=10m", "--log-opt", "max-file=2")
}
func (m *Manager) setState(state State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.store.save(state); err != nil {
		return err
	}
	m.states[state.ServiceID] = state
	return nil
}
func (m *Manager) updateState(id string, change func(*State) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, ok := m.states[id]
	if !ok {
		return errors.New("managed state unavailable")
	}
	if err := change(&state); err != nil {
		return err
	}
	if err := m.store.save(state); err != nil {
		return err
	}
	m.states[id] = state
	return nil
}
func (m *Manager) ownedContainer(ctx context.Context, id string) error {
	if !safeServiceID.MatchString(id) {
		return errors.New("invalid service identity")
	}
	output, err := m.command(ctx, "container", "inspect", "--format", "{{json .Config.Labels}}", containerName(id))
	if err != nil {
		return err
	}
	var labels map[string]string
	if json.Unmarshal([]byte(output), &labels) != nil || labels["dev.tyravex.managed"] != "true" || labels["dev.tyravex.service"] != id || labels["dev.tyravex.node"] != m.nodeID {
		return errors.New("container ownership mismatch")
	}
	return nil
}
func (m *Manager) helper(ctx context.Context, payload protocol.ServiceInstallPayloadV2, phase, image, entrypoint string, arguments ...string) (string, error) {
	return m.helperWithFiles(ctx, payload, phase, image, entrypoint, "", arguments...)
}
func (m *Manager) helperWithFiles(ctx context.Context, payload protocol.ServiceInstallPayloadV2, phase, image, entrypoint, staging string, arguments ...string) (string, error) {
	return m.helperWithInputs(ctx, payload, phase, image, entrypoint, staging, nil, arguments...)
}
func (m *Manager) helperWithInputs(ctx context.Context, payload protocol.ServiceInstallPayloadV2, phase, image, entrypoint, staging string, values map[string]string, arguments ...string) (string, error) {
	name := "tyravex-init-" + payload.ServiceID + "-" + phase
	args := append([]string{"container", "run", "--rm", "--name", name}, m.common(payload.ServiceID, payload.Resources)...)
	args = append(args, "--label", "dev.tyravex.job="+payload.JobID, "--user", "1000:1000", "--env", "HOME=/tmp", "--env", "GIT_TERMINAL_PROMPT=0", "--env", "GIT_CONFIG_NOSYSTEM=1", "--env", "PROJECT_DIRECTORY="+path.Join("/app/project", payload.Project.Subdirectory), "--mount", "type=volume,source="+volumeName(payload.ServiceID)+",target=/app,volume-nocopy", "--workdir", "/app")
	if values != nil {
		filename, err := gameEnvironmentFile(values)
		if err != nil {
			return "", err
		}
		defer os.Remove(filename)
		args = append(args, "--env-file", filename)
	}
	if phase == "prepare" {
		args = append(args, "--user", "0:0", "--cap-add", "CHOWN")
	}
	if staging != "" {
		args = append(args, "--user", "0:0", "--cap-add", "DAC_OVERRIDE", "--cap-add", "CHOWN", "--mount", "type=bind,source="+staging+",target=/tyravex-source,readonly")
	}
	args = append(args, "--entrypoint", entrypoint, image)
	args = append(args, arguments...)
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		labels, err := m.command(cleanup, "container", "inspect", "--format", "{{json .Config.Labels}}", name)
		var values map[string]string
		if err == nil && json.Unmarshal([]byte(labels), &values) == nil && values["dev.tyravex.node"] == m.nodeID && values["dev.tyravex.service"] == payload.ServiceID && values["dev.tyravex.job"] == payload.JobID {
			_, _ = m.command(cleanup, "container", "rm", "--force", name)
		}
	}()
	return m.command(ctx, args...)
}
func (m *Manager) Install(ctx context.Context, payload protocol.ServiceInstallPayloadV2, values map[string]string) error {
	return m.install(ctx, payload, values, nil)
}
func (m *Manager) InstallFiles(ctx context.Context, payload protocol.ServiceInstallPayloadV2, values map[string]string, files *protocol.ProjectFilesBundle) error {
	checked, err := protocol.ValidateProjectFilesBundle(files, payload.Project)
	if err != nil {
		return err
	}
	return m.install(ctx, payload, values, checked)
}
func (m *Manager) install(ctx context.Context, payload protocol.ServiceInstallPayloadV2, values map[string]string, files *protocol.ProjectFilesBundle) error {
	if err := protocol.ValidateServiceInstallPayloadV2(payload); err != nil {
		return err
	}
	if err := validateDedicatedGame(payload, values, true); err != nil {
		return err
	}
	if payload.Project.Kind == "files" && files == nil {
		return errors.New("uploaded project data unavailable")
	}
	if payload.NodeID != m.nodeID {
		return errors.New("installation targets another node")
	}
	allowed := make(map[string]bool)
	for _, variable := range payload.Variables {
		allowed[variable.Key] = true
		if variable.Required && values[variable.Key] == "" {
			return errors.New("required environment value is missing")
		}
	}
	for key, value := range values {
		if !allowed[key] || strings.ContainsAny(value, "\r\n\x00") {
			return errors.New("invalid installation environment")
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m.mu.Lock()
	if _, exists := m.active[payload.ServiceID]; exists {
		m.mu.Unlock()
		return errors.New("installation already active")
	}
	m.active[payload.ServiceID] = cancel
	m.mu.Unlock()
	defer func() { m.mu.Lock(); delete(m.active, payload.ServiceID); m.mu.Unlock() }()
	stableValues := make(map[string]string, len(values))
	for key, value := range values {
		// Short-lived account credentials can rotate without changing the installation recipe.
		if key != "HYTALE_DOWNLOAD_CREDENTIALS" && key != "HYTALE_SERVER_SESSION_TOKEN" && key != "HYTALE_SERVER_IDENTITY_TOKEN" {
			stableValues[key] = value
		}
	}
	signature := payload
	signature.JobID = ""
	data, _ := json.Marshal(struct {
		Configuration protocol.ServiceInstallPayloadV2
		Environment   map[string]string
	}{signature, stableValues})
	mac := hmac.New(sha256.New, []byte(m.token))
	mac.Write(data)
	fingerprint := hex.EncodeToString(mac.Sum(nil))
	m.mu.Lock()
	previous, known := m.states[payload.ServiceID]
	m.mu.Unlock()
	if known && previous.Fingerprint != fingerprint {
		return protocol.InstallConfigurationChanged
	}
	exists, err := m.command(ctx, "container", "ls", "--all", "--filter", "name=^/"+containerName(payload.ServiceID)+"$", "--format", "{{.Names}}")
	if err != nil {
		return protocol.InstallDockerUnavailable
	}
	if strings.TrimSpace(exists) != "" {
		if !known || !previous.Ready || m.ownedContainer(ctx, payload.ServiceID) != nil {
			return protocol.InstallReconciliationRequired
		}
		return nil
	}
	volume, err := m.command(ctx, "volume", "ls", "--filter", "name=^"+volumeName(payload.ServiceID)+"$", "--format", "{{.Name}}")
	if err != nil {
		return err
	}
	if strings.TrimSpace(volume) != "" {
		if err := m.validateMinecraftRecovery(ctx, payload, previous, known); err != nil {
			return err
		}
	}
	images := []string{m.scannerImage, payload.Runtime.Image}
	if payload.Project.Kind == "" {
		images = append(images, m.gitImage)
	}
	for _, image := range images {
		if _, err := m.command(ctx, "image", "pull", image); err != nil {
			return protocol.InstallImageUnavailable
		}
	}
	if strings.TrimSpace(volume) == "" {
		args := append([]string{"volume", "create"}, m.labels(payload.ServiceID)...)
		args = append(args, volumeName(payload.ServiceID))
		if _, err := m.command(ctx, args...); err != nil {
			return protocol.InstallPreparationFailed
		}
	}
	state := State{ServiceID: payload.ServiceID, NodeID: m.nodeID, Fingerprint: fingerprint, Image: payload.Runtime.Image, Commit: payload.Project.Commit, DiskMB: payload.Resources.DiskMB, Configuration: &payload}
	if err := m.setState(state); err != nil {
		return err
	}
	// Initialize only a newly created or verified empty, owned service volume.
	if _, err := m.helper(ctx, payload, "prepare", m.scannerImage, "chown", "1000:1000", "/app"); err != nil {
		return protocol.InstallPreparationFailed
	}
	_, managedSteam := steamgames.Lookup(payload.Egg.Key)
	if payload.Project.Kind == "native-game" || payload.Project.Kind == "hytale" || managedSteam || payload.Project.Kind == "steam" && payload.Project.AppID == 294420 {
		if err := m.installDedicatedGame(ctx, payload, values); err != nil {
			return err
		}
	} else if payload.Project.Kind == "steam" {
		if err := m.installSteam(ctx, payload); err != nil {
			return err
		}
	} else if payload.Project.Kind == "minecraft-proxy" {
		if _, err := m.helper(ctx, payload, "proxy-directory", m.scannerImage, "mkdir", "-p", "/app/project"); err != nil {
			return err
		}
		result, err := m.workspaceHelper(ctx, payload, payload.JobID+"-proxy", workspacefs.Request{Operation: "proxy.install", SoftwareArtifact: payload.Project.Artifact, ProxySettings: payload.Project.Proxy})
		if err != nil {
			return err
		}
		if !result.OK {
			return errors.New(result.Error)
		}
	} else if payload.Project.Kind == "minecraft" {
		if _, err := m.helper(ctx, payload, "minecraft-directory", m.scannerImage, "mkdir", "-p", "/app/project"); err != nil {
			return protocol.InstallPreparationFailed
		}
		if !m.WorkspaceEnabled() {
			return protocol.InstallHelperUnavailable
		}
		artifact := minecraftArtifact(payload.Project)
		result, err := m.workspaceHelper(ctx, payload, payload.JobID+"-minecraft", workspacefs.Request{Operation: "minecraft.install", SoftwareArtifact: payload.Project.SoftwareArtifact, MinecraftArtifact: &artifact, EULAAccepted: payload.Project.EULAAccepted})
		if err != nil {
			return protocol.InstallPreparationFailed
		}
		if !result.OK {
			if result.Error == "MINECRAFT_DOWNLOAD_FAILED" {
				return protocol.InstallDownloadFailed
			}
			return protocol.InstallPreparationFailed
		}
	} else if payload.Project.Kind == "files" {
		if err := m.importProjectFiles(ctx, payload, files); err != nil {
			return err
		}
		paths := []string{}
		for _, file := range files.Files {
			paths = append(paths, file.Path)
		}
		if err := m.updateState(payload.ServiceID, func(s *State) error { s.UploadedPaths = paths; return nil }); err != nil {
			return err
		}
	} else {
		// No shell interpolation, submodule recursion, host Git config, or mutable branch checkout.
		for index, arguments := range [][]string{{"init", "/app/project"}, {"-C", "/app/project", "remote", "add", "origin", payload.Project.RepositoryURL}, {"-C", "/app/project", "-c", "protocol.file.allow=never", "-c", "protocol.ext.allow=never", "fetch", "--depth=1", "--no-tags", "origin", payload.Project.Commit}, {"-C", "/app/project", "checkout", "--detach", "FETCH_HEAD"}} {
			if _, err := m.helper(ctx, payload, "git"+strconv.Itoa(index), m.gitImage, "git", arguments...); err != nil {
				return err
			}
		}
		commit, err := m.helper(ctx, payload, "verify", m.gitImage, "git", "-C", "/app/project", "rev-parse", "HEAD")
		if err != nil || strings.TrimSpace(commit) != payload.Project.Commit {
			return errors.New("project commit verification failed")
		}
	}
	if err := m.createRuntime(ctx, payload, values, fingerprint); err != nil {
		return protocol.InstallRuntimeFailed
	}
	if err := m.checkDisk(ctx, payload.ServiceID); err != nil {
		return err
	}
	return m.updateState(payload.ServiceID, func(state *State) error {
		state.Ready = true
		state.Prepared = payload.Project.Kind == "minecraft" || payload.Project.Kind == "minecraft-proxy" || payload.Project.Kind == "steam" || payload.Project.Kind == "native-game" || payload.Project.Kind == "hytale"
		state.AppliedSHA = payload.Project.SHA256
		return nil
	})
}

func (m *Manager) createRuntime(ctx context.Context, payload protocol.ServiceInstallPayloadV2, values map[string]string, fingerprint string) error {
	m.invalidateMetricSample(payload.ServiceID)
	directory := path.Join("/app/project", payload.Project.Subdirectory)
	environment, err := os.CreateTemp("", "tyravex-env-*")
	if err != nil {
		return errors.New("environment staging unavailable")
	}
	defer os.Remove(environment.Name())
	if err = environment.Chmod(0600); err != nil {
		environment.Close()
		return errors.New("environment staging permissions failed")
	}
	names := make([]string, 0, len(values))
	for key := range values {
		if key == "HYTALE_DOWNLOAD_CREDENTIALS" {
			continue
		}
		names = append(names, key)
	}
	sort.Strings(names)
	for _, key := range names {
		if _, err = fmt.Fprintf(environment, "%s=%s\n", key, values[key]); err != nil {
			environment.Close()
			return errors.New("environment staging failed")
		}
	}
	if err = environment.Close(); err != nil {
		return errors.New("environment staging failed")
	}
	create := append([]string{"container", "create", "--name", containerName(payload.ServiceID)}, m.common(payload.ServiceID, payload.Resources)...)
	create = reviewedNativeProcessLimit(create, payload)
	m.mu.Lock()
	transfer := m.states[payload.ServiceID].TransferID
	role := m.states[payload.ServiceID].TransferRole
	m.mu.Unlock()
	if transfer != "" && role == "incoming" {
		create = append(create, "--label", "dev.tyravex.transfer="+transfer)
	}
	restartPolicy := "unless-stopped"
	if payload.Project.Kind == "hytale" || payload.Catalog.Startup.Mode == "steam-game" || payload.Project.Kind == "native-game" || usesMinecraftApplicationStop(payload) {
		restartPolicy = "no"
	}
	create = append(create, "--label", "dev.tyravex.fingerprint="+fingerprint, "--interactive", "--restart", restartPolicy, "--user", "1000:1000", "--mount", "type=volume,source="+volumeName(payload.ServiceID)+",target=/app,volume-nocopy", "--workdir", directory, "--env", "HOME=/tmp", "--env-file", environment.Name())
	// This container option is owned by a reviewed compiled recipe, never by catalog input.
	if recipe, ok := nativearchive.Lookup(payload.Egg.Key); ok && recipe.Init {
		create = append(create, "--init")
	}
	if recipe, ok := nativearchive.Lookup(payload.Egg.Key); ok && recipe.Terminal {
		create = append(create, "--tty")
	}
	if recipe, ok := steamgames.Lookup(payload.Egg.Key); ok && recipe.Terminal {
		create = append(create, "--tty")
	}
	if payload.Project.Kind == "minecraft" || payload.Project.Kind == "minecraft-proxy" {
		create = append(create, "--stop-timeout", "60")
		create = append(create, minecraftRuntimeMounts(payload)...)
	}
	if payload.Project.Kind == "steam" {
		create = append(create, "--stop-signal", "SIGINT", "--stop-timeout", "120")
	}
	for _, binding := range runtimeBindings(payload) {
		create = append(create, "--publish", publishBinding(binding))
	}
	entrypoint := "npm"
	arguments := []string{"start"}
	if payload.Catalog.Startup.Mode == "node-file" {
		entrypoint = "node"
		arguments = []string{*payload.Catalog.Startup.Entrypoint}
	}
	if payload.Catalog.Startup.Mode == "python-file" {
		entrypoint = path.Join(directory, ".venv/bin/python")
		arguments = []string{*payload.Catalog.Startup.Entrypoint}
	}
	if payload.Catalog.Startup.Mode == "java-jar" {
		entrypoint = "java"
		arguments = minecraftProjectArguments(payload.Project)
	}
	if payload.Project.Kind == "hytale" {
		entrypoint = "/bin/sh"
		arguments = []string{"-c", hytale.StartupScript}
	}
	if payload.Project.Kind == "steam" {
		entrypoint = "/bin/sh"
		arguments = []string{"-c", steamcmd.StartupScript}
		if payload.Project.AppID == 294420 {
			arguments = []string{"-c", sevendaystodie.StartupScript}
		}
	}
	if recipe, ok := steamgames.Lookup(payload.Egg.Key); ok {
		raw, err := recipe.LaunchConfiguration(payload.Catalog.ProfileID)
		if err != nil {
			return err
		}
		entrypoint = "python3"
		arguments = []string{"-c", steamgames.LauncherFor(recipe), string(raw)}
		create = append(create, "--env", "TYRAVEX_GAME_HOST_PORT="+strconv.Itoa(payload.Project.HostPort))
	}
	if recipe, ok := nativearchive.Lookup(payload.Egg.Key); ok {
		raw, err := json.Marshal(recipe)
		if err != nil {
			return err
		}
		entrypoint = "python3"
		arguments = []string{"-c", nativearchive.LauncherFor(recipe), string(raw)}
		create = append(create, "--env", "TYRAVEX_GAME_ADVERTISED_IP="+payload.Project.AdvertisedIP, "--env", "TYRAVEX_GAME_HOST_PORT="+strconv.Itoa(payload.Project.HostPort), "--stop-signal", recipe.StopSignal, "--stop-timeout", strconv.Itoa(recipe.StopTimeoutSeconds))
	}
	create = append(create, "--entrypoint", entrypoint, steamRuntimeImage(payload))
	create = append(create, arguments...)
	_, err = m.command(ctx, create...)
	return err
}

func (m *Manager) observeStart(ctx context.Context, id string) error {
	return m.observeStartWithSoftware(ctx, id, "")
}

func (m *Manager) observeStartWithSoftware(ctx context.Context, id, softwarePlanID string) error {
	completed := false
	defer func() {
		if !completed {
			cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = m.Stop(cleanup, id)
		}
	}()
	if err := m.start(ctx, id, softwarePlanID); err != nil {
		return err
	}
	for attempt := 0; attempt < 3; attempt++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(m.settleInterval):
		}
		running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
		if err != nil || strings.TrimSpace(running) != "true" {
			_ = m.Stop(context.Background(), id)
			return errors.New("service process exited during startup")
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	completed = true
	return nil
}
func (m *Manager) Start(ctx context.Context, id string) error {
	return m.start(ctx, id, "")
}

func (m *Manager) start(ctx context.Context, id, softwarePlanID string) error {
	m.invalidateMetricSample(id)
	m.mu.Lock()
	state, known := m.states[id]
	m.mu.Unlock()
	// Hytale cold starts require a fresh session from the validated panel command.
	if state.Configuration != nil && state.Configuration.Project.Kind == "hytale" && ctx.Value(hytaleSessionKey{}) != true {
		return errors.New("HYTALE_SESSION_REFRESH_REQUIRED")
	}
	if state.TransferID != "" {
		return errors.New("SERVICE_TRANSFER_ACTIVE")
	}
	// Only the internal start of the owning software operation can retain this gate.
	if state.SoftwarePending != "" && (softwarePlanID == "" || state.SoftwarePending != softwarePlanID) {
		return errors.New("SOFTWARE_RECOVERY_REQUIRED")
	}
	if state.MinecraftPending != "" {
		return errors.New("MC_RECOVERY_REQUIRED")
	}
	if known && state.Configuration != nil && !state.Prepared {
		return errors.New("PROJECT_FILES_REQUIRED")
	}
	if err := m.ownedContainer(ctx, id); err != nil {
		return err
	}
	if err := m.checkDisk(ctx, id); err != nil {
		return err
	}
	if state.Configuration != nil && (state.Configuration.Project.Kind == "minecraft" || state.Configuration.Project.Kind == "minecraft-proxy") {
		running, err := m.command(ctx, "container", "inspect", "--format", "{{.State.Running}}", containerName(id))
		if err != nil {
			return err
		}
		if strings.TrimSpace(running) == "true" {
			return nil
		}
		if state.Configuration.Project.Kind == "minecraft-proxy" {
			result, err := m.workspaceHelper(ctx, *state.Configuration, id+"-proxy-settings", workspacefs.Request{Operation: "proxy.configure", ProxySettings: state.Configuration.Project.Proxy})
			if err != nil {
				return err
			}
			if !result.OK {
				return errors.New(result.Error)
			}
		} else if err = m.prepareMinecraftStart(ctx, *state.Configuration); err != nil {
			return err
		}
	}
	if _, err := m.command(ctx, "container", "start", containerName(id)); err != nil {
		return err
	}
	return nil
}
func (m *Manager) Stop(ctx context.Context, id string) error {
	m.invalidateMetricSample(id)
	if err := m.ownedContainer(ctx, id); err != nil {
		return err
	}
	if err := m.stopDedicatedGame(ctx, id); err != nil {
		return err
	}
	_, err := m.command(ctx, "container", "stop", "--time", m.stopTimeout(id), containerName(id))
	return err
}
func (m *Manager) Restart(ctx context.Context, id string) error {
	m.mu.Lock()
	fenced := m.states[id].TransferID != ""
	m.mu.Unlock()
	if fenced {
		return errors.New("SERVICE_TRANSFER_ACTIVE")
	}
	m.mu.Lock()
	state := m.states[id]
	m.mu.Unlock()
	if state.Configuration != nil && state.Configuration.Project.Kind == "hytale" && ctx.Value(hytaleSessionKey{}) != true {
		return errors.New("HYTALE_SESSION_REFRESH_REQUIRED")
	}
	if state.MinecraftPending != "" {
		return errors.New("MC_RECOVERY_REQUIRED")
	}
	if state.SoftwarePending != "" {
		return errors.New("SOFTWARE_RECOVERY_REQUIRED")
	}
	m.invalidateMetricSample(id)
	if err := m.ownedContainer(ctx, id); err != nil {
		return err
	}
	if err := m.checkDisk(ctx, id); err != nil {
		return err
	}
	managedSteam := false
	if state.Configuration != nil {
		_, managedSteam = steamgames.Lookup(state.Configuration.Egg.Key)
	}
	if state.Configuration != nil && (managedSteam || state.Configuration.Project.Kind == "native-game" || state.Configuration.Project.Kind == "minecraft" || state.Configuration.Project.Kind == "minecraft-proxy" || state.Configuration.Project.Kind == "steam" && state.Configuration.Project.AppID == 294420) {
		if err := m.Stop(ctx, id); err != nil {
			return err
		}
		return m.Start(ctx, id)
	}
	_, err := m.command(ctx, "container", "restart", "--time", m.stopTimeout(id), containerName(id))
	return err
}
