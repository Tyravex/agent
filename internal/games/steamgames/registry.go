// Package steamgames owns reviewed native Linux Steam recipes, not remote installation scripts.
package steamgames

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Tyravex/agent/internal/games/nativeruntime"
	solaceRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/solace"
	svenRuntime "github.com/Tyravex/agent/internal/games/steamgames/runtime/svencoop"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed recipes/*.json
var files embed.FS

type Port struct {
	Name          string `json:"name"`
	Protocol      string `json:"protocol"`
	ContainerPort int    `json:"containerPort"`
	HostOffset    int    `json:"hostOffset"`
	Purpose       string `json:"purpose"`
}
type Variable struct {
	Name     string   `json:"name"`
	Default  string   `json:"default"`
	Secret   bool     `json:"secret"`
	MaxBytes int      `json:"maxBytes"`
	Min      *int     `json:"min,omitempty"`
	Max      *int     `json:"max,omitempty"`
	Choices  []string `json:"choices,omitempty"`
}
type PortRange struct {
	Minimum int `json:"minimum"`
	Maximum int `json:"maximum"`
}

type Profile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Automation string `json:"automation,omitempty"`
}

type Recipe struct {
	Profiles              []Profile  `json:"profiles,omitempty"`
	PrimaryPortRange      *PortRange `json:"primaryPortRange,omitempty"`
	ReadyProbe            string     `json:"readyProbe,omitempty"`
	Terminal              bool       `json:"terminal,omitempty"`
	LibraryDirectories    []string   `json:"libraryDirectories,omitempty"`
	StopCommand           string     `json:"stopCommand,omitempty"`
	ConsoleInput          bool       `json:"consoleInput,omitempty"`
	Configuration         string     `json:"configuration,omitempty"`
	ID                    string     `json:"id"`
	EggKey                string     `json:"eggKey"`
	Name                  string     `json:"name"`
	InstallBranch         string     `json:"installBranch,omitempty"`
	SteamMod              string     `json:"steamMod,omitempty"`
	InstallTimeoutSeconds int        `json:"installTimeoutSeconds,omitempty"`
	AppID                 int        `json:"appId"`
	MemoryMB              int64      `json:"memoryMb"`
	DiskMB                int64      `json:"diskMb"`
	Binary                string     `json:"binary"`
	Directory             string     `json:"directory"`
	Args                  []string   `json:"args"`
	Ports                 []Port     `json:"ports"`
	Variables             []Variable `json:"variables"`
	StopSignal            string     `json:"stopSignal"`
	StopTimeoutSeconds    int        `json:"stopTimeoutSeconds"`
	ReadySaveDirectory    string     `json:"readySaveDirectory,omitempty"`
	ReadyPattern          string     `json:"readyPattern"`
	Upstream              string     `json:"upstream"`
}

var recipes = load()

func load() map[string]Recipe {
	entries, err := files.ReadDir("recipes")
	if err != nil {
		panic(err)
	}
	result := map[string]Recipe{}
	for _, entry := range entries {
		data, err := files.ReadFile("recipes/" + entry.Name())
		if err != nil {
			panic(err)
		}
		var recipe Recipe
		if json.Unmarshal(data, &recipe) != nil || recipe.ID == "" || recipe.EggKey == "" || recipe.AppID < 1 || len(recipe.Ports) == 0 || len(recipe.Ports) > 8 || recipe.MemoryMB < 128 || recipe.DiskMB < 1 {
			panic("invalid built-in Steam recipe")
		}
		if !validCompiledInstallBranch(recipe) {
			panic("unreviewed Steam branch")
		}
		if recipe.InstallTimeoutSeconds != 0 && (recipe.InstallTimeoutSeconds < 60 || recipe.InstallTimeoutSeconds > 7200) {
			panic("invalid compiled installation timeout")
		}
		if recipe.SteamMod != "" && (recipe.AppID != 90 || recipe.SteamMod != "cstrike") {
			panic("unreviewed Steam mod")
		}
		if recipe.StopCommand != "" && ((recipe.StopCommand != "quit" && !(recipe.ID == "necesse" && recipe.AppID == 1169370 && recipe.StopCommand == "stop") && !(recipe.ID == "dont-starve-together" && recipe.AppID == 343050 && recipe.StopCommand == "c_shutdown()")) || !recipe.ConsoleInput) {
			panic("unreviewed Steam stop command")
		}
		if _, duplicate := result[recipe.EggKey]; duplicate {
			panic("duplicate built-in Steam recipe")
		}
		result[recipe.EggKey] = recipe
	}
	return result
}

// Profile IDs are allowlisted by the compiled recipe; automation remains disabled until separately configured.
func (r Recipe) ValidProfile(id *string) bool {
	if id == nil {
		return true
	}
	for _, profile := range r.Profiles {
		if profile.ID == *id {
			return true
		}
	}
	return false
}
func Lookup(key string) (Recipe, bool) { recipe, ok := recipes[key]; return recipe, ok }
func All() []Recipe {
	result := []Recipe{}
	for _, r := range recipes {
		result = append(result, r)
	}
	return result
}
func Capability(r Recipe) string { return "service.steamcmd." + r.ID + ".v1" }
func (r Recipe) FirstPort() int {
	if r.PrimaryPortRange != nil {
		return r.PrimaryPortRange.Minimum
	}
	return 1024
}

func (r Recipe) LastPort() int {
	maximum := 0
	for _, p := range r.Ports {
		if p.HostOffset > maximum {
			maximum = p.HostOffset
		}
	}
	last := 65535 - maximum
	if r.PrimaryPortRange != nil && r.PrimaryPortRange.Maximum < last {
		last = r.PrimaryPortRange.Maximum
	}
	return last
}

var digits = regexp.MustCompile(`^[0-9]+$`)

// InstallTimeout is trusted recipe metadata, not a remote extension of execution time.
func (r Recipe) InstallTimeout() time.Duration {
	if r.InstallTimeoutSeconds != 0 {
		return time.Duration(r.InstallTimeoutSeconds) * time.Second
	}
	return 30 * time.Minute
}

func (r Recipe) Environment(values map[string]string) (map[string]string, error) {
	result := map[string]string{}
	for _, field := range r.Variables {
		value, ok := values[field.Name]
		if !ok {
			value = field.Default
		}
		if len(value) > field.MaxBytes || strings.ContainsAny(value, "\r\n\x00") {
			return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
		if field.Min != nil || field.Max != nil {
			n, err := strconv.Atoi(value)
			if !digits.MatchString(value) || err != nil || field.Min != nil && n < *field.Min || field.Max != nil && n > *field.Max {
				return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
			}
		}
		if len(field.Choices) > 0 {
			found := false
			for _, choice := range field.Choices {
				found = found || value == choice
			}
			if !found {
				return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
			}
		}
		result[field.Name] = value
	}
	for key := range values {
		if _, ok := result[key]; !ok {
			return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
	}
	if r.ID == "solace-crafting" {
		if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`).MatchString(result["WORLD_NAME"]) || !regexp.MustCompile(`^([1-9]|1[0-6])$`).MatchString(result["MAX_PLAYERS"]) || strings.TrimSpace(result["SERVER_NAME"]) == "" {
			return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
		for _, key := range []string{"SERVER_NAME", "DESCRIPTION", "WORLD_NAME"} {
			for _, char := range result[key] {
				if char < 32 || char == 127 {
					return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
				}
			}
		}
	}
	// World names are file stems, not owner-provided paths or launcher flags.
	if r.ID == "necesse" && !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`).MatchString(result["WORLD_NAME"]) {
		return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "dont-starve-together" {
		token := result["CLUSTER_TOKEN"]
		if result["LAN_ONLY"] == "false" && token == "" {
			return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
		for _, char := range token {
			if char < 33 || char > 126 {
				return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
			}
		}
	}
	// Never allow a world stem to escape its save directory or install a default administrator password.
	if r.ID == "project-zomboid" && (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`).MatchString(result["WORLD_NAME"]) || len(result["ADMIN_PASSWORD"]) < 8) {
		return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "puck" {
		if strings.TrimSpace(result["SERVER_NAME"]) == "" {
			return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
		for _, c := range result["SERVER_NAME"] {
			if c < 32 || c == 127 || c == 133 || c == 0x2028 || c == 0x2029 {
				return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
			}
		}
	}
	if r.ID == "insurgency-sandstorm" {
		if strings.TrimSpace(result["SERVER_NAME"]) == "" {
			return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
		for _, c := range result["SERVER_NAME"] {
			if c < 32 || c == 127 || c == 133 || c == 0x2028 || c == 0x2029 {
				return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
			}
		}
	}
	// Unreal reparses argv: constrain quoted server names before launch, not just shell escaping.
	if r.ID == "operation-harsh-doorstop" && !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) {
		return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "jc3mp" {
		if strings.TrimSpace(result["SERVER_NAME"]) == "" || (result["JOIN_PASSWORD"] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(result["JOIN_PASSWORD"])) {
			return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
		}
		for _, c := range result["SERVER_NAME"] {
			if c < 32 || c == 127 || c == 133 || c == 0x2028 || c == 0x2029 {
				return nil, errors.New("STEAM_GAME_CONFIGURATION_INVALID")
			}
		}
	}
	if r.ID == "nuclear-option" {
		if err := validateNuclearOptionEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "longvinter" {
		if err := validateLongvinterEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "mordhau" {
		if err := validateMordhauEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "renown" {
		if err := validateRenownEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "humanitz" {
		if err := validateHumanitzEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "plains-of-pain" {
		if err := validatePlainsOfPainEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "rising-world-unity" {
		if err := validateRisingWorldEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "holdfast-naw" {
		if err := validateHoldfastEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "satisfactory" {
		if err := validateSatisfactoryEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "eco" {
		if err := validateEcoEnvironment(result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

const BaseImage = "docker.io/steamcmd/steamcmd@sha256:a42d62fd3bf4f0a70d4d83c16dfd03a080a50ab02dab91cf2e32e6084e14a509"
const RuntimeImage = nativeruntime.Image

// Compatibility alias preserves existing callers without duplicating the runtime definition.
var Dockerfile = nativeruntime.Dockerfile

//go:embed launch.py
var launchScript string

//go:embed configuration/*.py
var configurationFiles embed.FS

// LauncherFor keeps each Docker command bounded by embedding only that game's configuration handler.
func ConfigurationFile(name string) ([]byte, error) {
	if name == "bounded_file.py" {
		return []byte(nativeruntime.BoundedFiles), nil
	}
	return configurationFiles.ReadFile("configuration/" + name)
}
func LauncherFor(recipe Recipe) string {
	if recipe.ID == "solace-crafting" && recipe.AppID == 1086950 {
		return solaceRuntime.Launcher
	}
	if recipe.ID == "counter-strike-1-6-vanilla" && recipe.AppID == 90 {
		handler, err := configurationFiles.ReadFile("configuration/counter_strike16_profile.py")
		if err != nil {
			panic(err)
		}
		return string(handler) + "\n" + launchScript
	}
	if recipe.Configuration == "" {
		return "def configure_native_game(recipe, base):\n    return\n" + launchScript
	}
	handlers := map[string]string{"barotrauma": "configure_barotrauma", "craftopia": "configure_craftopia", "arma-reforger": "configure_reforger", "citadel": "configure_citadel", "dont-starve-together": "configure_dst", "archean": "configure_archean", "rust": "configure_rust", "necesse": "configure_necesse", "quake-live": "configure_quake_live", "project-zomboid": "configure_project_zomboid", "puck": "configure_puck", "insurgency-sandstorm": "configure_sandstorm", "operation-harsh-doorstop": "configure_ohd", "jc3mp": "configure_jc3mp", "nuclear-option": "configure_nuclear_option", "longvinter": "configure_longvinter", "mordhau": "configure_mordhau", "renown": "configure_renown", "humanitz": "configure_humanitz", "plains-of-pain": "configure_plains_of_pain", "rising-world-unity": "configure_rising_world", "holdfast-naw": "configure_holdfast", "satisfactory": "configure_satisfactory", "eco": "configure_eco"}
	function, ok := handlers[recipe.Configuration]
	if !ok {
		return "raise SystemExit('STEAM_GAME_CONFIGURATION_UNSUPPORTED')\n"
	}
	common, err := configurationFiles.ReadFile("configuration/common.py")
	if err != nil {
		panic(err)
	}
	handler, err := configurationFiles.ReadFile("configuration/" + recipe.Configuration + ".py")
	if err != nil {
		panic(err)
	}
	if recipe.Configuration == "eco" || recipe.Configuration == "satisfactory" || recipe.Configuration == "holdfast-naw" || recipe.Configuration == "rising-world-unity" || recipe.Configuration == "plains-of-pain" || recipe.Configuration == "humanitz" || recipe.Configuration == "renown" || recipe.Configuration == "mordhau" || recipe.Configuration == "longvinter" || recipe.Configuration == "nuclear-option" || recipe.Configuration == "jc3mp" || recipe.Configuration == "citadel" || recipe.Configuration == "dont-starve-together" || recipe.Configuration == "archean" || recipe.Configuration == "rust" || recipe.Configuration == "necesse" || recipe.Configuration == "quake-live" || recipe.Configuration == "project-zomboid" || recipe.Configuration == "puck" || recipe.Configuration == "insurgency-sandstorm" {
		boundary, err := ConfigurationFile("bounded_file.py")
		if err != nil {
			panic(err)
		}
		common = append(common, boundary...)
		helper, err := configurationFiles.ReadFile("configuration/bounded_ini.py")
		if err != nil {
			panic(err)
		}
		common = append(common, helper...)
	}
	if recipe.ID == "satisfactory" || recipe.ID == "humanitz" || recipe.ID == "mordhau" || recipe.ID == "renown" {
		helper, err := configurationFiles.ReadFile("configuration/unreal_ini.py")
		if err != nil {
			panic(err)
		}
		common = append(common, helper...)
	}
	if recipe.ID == "jc3mp" {
		common = append(common, []byte("\n"+nativeruntime.StdinSupervisor)...)
	}
	if recipe.ID == "renown" {
		helper, err := configurationFiles.ReadFile("configuration/renown_vendor.py")
		if err != nil {
			panic(err)
		}
		common = append(common, helper...)
		supervisor, err := configurationFiles.ReadFile("configuration/renown_supervisor.py")
		if err != nil {
			panic(err)
		}
		common = append(common, supervisor...)
	}

	if recipe.ID == "satisfactory" {
		for _, name := range []string{"satisfactory_api.py", "satisfactory_supervisor.py"} {
			data, err := configurationFiles.ReadFile("configuration/" + name)
			if err != nil {
				panic(err)
			}
			common = append(common, data...)
			common = append(common, '\n')
		}
	}

	if recipe.ID == "eco" {
		data, err := configurationFiles.ReadFile("configuration/eco_supervisor.py")
		if err != nil {
			panic(err)
		}
		common = append(common, data...)
		common = append(common, '\n')
	}
	return string(common) + "\n" + string(handler) + "\nconfigure_native_game = " + function + "\n" + launchScript
}

func (r Recipe) InstallScript() string {
	// Only the pinned non-audio native fixture is allowed; never download the full application.
	if r.ID == "solace-crafting" && r.AppID == 1086950 {
		return "python3 -B /opt/tyravex/solace/control/install.py\n"
	}
	// This game uses exact server-only depot files. Never fall back to a full app_update download.
	if r.ID == "svencoop" && r.AppID == 276060 {
		return "python3 -B -c '" + strings.ReplaceAll(svenRuntime.Installer, "'", "'\"'\"'") + "'\n"
	}
	// The app ID is a compiled integer. No catalog or user text is interpolated into shell code.
	if !validCompiledInstallBranch(r) {
		panic("unreviewed Steam branch")
	}
	updates := fmt.Sprintf("+app_update %d validate", r.AppID)
	if r.ID == "rust" && r.AppID == 258550 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 258550 -beta public validate"
	}
	if r.ID == "humanitz" && r.AppID == 2728330 && r.InstallBranch == "linuxbranch" {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 2728330 -beta linuxbranch validate"
	}
	// Steam retains an earlier beta selection; explicitly return this reviewed server to stable.
	if r.ID == "garrys-mod" && r.AppID == 4020 {
		updates = "+app_update 4020 -beta public validate"
	}
	// Steam's free-to-download platform metadata currently requires a Windows download pass.
	// Those files are never executed: the subsequent Linux validation and ELF checks are mandatory.
	if r.ID == "left-4-dead-2" && r.AppID == 222860 {
		updates = "+@sSteamCmdForcePlatformType windows +app_update 222860 validate +@sSteamCmdForcePlatformType linux +app_update 222860 validate"
	}
	// Pin the original game's native depot even if Steam cached another platform preference.
	if r.ID == "left-4-dead" && r.AppID == 222840 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 222840 validate"
	}
	// Keep this first recipe on the reviewed public Linux branch, regardless of earlier Steam preferences.
	if r.ID == "project-zomboid" && r.AppID == 380870 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 380870 -beta public validate"
	}
	// Puck's pre-release branch is not part of this reviewed stock-server contract.
	if r.ID == "puck" && r.AppID == 3481440 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 3481440 -beta public validate"
	}
	// Sandstorm's reviewed native dedicated server is App 581330, not the game client.
	if r.ID == "insurgency-sandstorm" && r.AppID == 581330 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 581330 -beta public validate"
	}
	// Only the public native dedicated depot is reviewed; no client or Windows fallback.
	if r.ID == "operation-harsh-doorstop" && r.AppID == 950900 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 950900 -beta public validate"
	}
	if r.ID == "jc3mp" && r.AppID == 619960 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 619960 -beta public validate"
	}
	if r.ID == "nuclear-option" && r.AppID == 3930080 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 3930080 -beta public validate"
	}
	if r.ID == "longvinter" && r.AppID == 1639880 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 1639880 -beta public validate"
	}
	if r.ID == "mordhau" && r.AppID == 629800 {
		updates = "+app_update 629800 validate"
	}
	postInstall := ""
	if r.ID == "renown" && r.AppID == 1512690 {
		updates = "+app_update 1512690 validate"
		postInstall = renownMetadataScript()
	}
	if r.ID == "plains-of-pain" && r.AppID == 2227360 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 2227360 validate"
	}
	if r.ID == "rising-world-unity" && r.AppID == 339010 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 339010 validate"
	}
	if r.ID == "holdfast-naw" && r.AppID == 1424230 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 1424230 validate"
	}
	if r.ID == "satisfactory" && r.AppID == 1690800 {
		updates = "+@sSteamCmdForcePlatformType linux +app_update 1690800 -beta public validate"
	}
	verification := ""
	if r.ID == "eco" && r.AppID == 739590 {
		verification = `test "$(od -An -tx1 -N5 "/app/project/EcoServer" | tr -d ' \n')" = 7f454c4602`
	}
	if r.ID == "satisfactory" && r.AppID == 1690800 {
		verification = `test "$(od -An -tx1 -N5 "/app/project/Engine/Binaries/Linux/FactoryServer-Linux-Shipping" | tr -d ' \n')" = 7f454c4602`
	}
	if r.ID == "holdfast-naw" && r.AppID == 1424230 {
		verification = `test "$(od -An -tx1 -N5 "/app/project/Holdfast NaW" | tr -d ' \n')" = 7f454c4602`
	}
	if r.ID == "rising-world-unity" && r.AppID == 339010 {
		verification = `test "$(od -An -tx1 -N5 /app/project/RisingWorldServer.x64 | tr -d ' \n')" = 7f454c4602`
	}
	if r.ID == "plains-of-pain" && r.AppID == 2227360 {
		verification = `test "$(od -An -tx1 -N5 /app/project/PlainsOfPain.x86_64 | tr -d ' \n')" = 7f454c4602`
	}
	if r.ID == "humanitz" && r.AppID == 2728330 {
		verification = `test "$(od -An -tx1 -N5 /app/project/HumanitZServer/Binaries/Linux/HumanitZServer-Linux-Shipping | tr -d ' \n')" = 7f454c4602`
	}
	if r.ID == "renown" && r.AppID == 1512690 {
		verification = `test "$(od -An -tx1 -N5 /app/project/Renown_Combat/Binaries/Linux/Renown_CombatServer-Linux-Shipping | tr -d ' \n')" = 7f454c4602`
	}

	if r.ID == "mordhau" && r.AppID == 629800 {
		verification = `test "$(od -An -tx1 -N5 /app/project/Mordhau/Binaries/Linux/MordhauServer-Linux-Shipping | tr -d ' \n')" = 7f454c4602`
	}
	if r.ID == "longvinter" && r.AppID == 1639880 {
		verification = `test "$(od -An -tx1 -N5 /app/project/Longvinter/Binaries/Linux/LongvinterServer-Linux-Shipping | tr -d ' \n')" = 7f454c4602`
	}
	if r.ID == "nuclear-option" && r.AppID == 3930080 {
		verification = `test "$(od -An -tx1 -N5 /app/project/NuclearOptionServer.x86_64 | tr -d ' \n')" = 7f454c4602`
	}
	if r.ID == "left-4-dead-2" && r.AppID == 222860 || r.ID == "left-4-dead" && r.AppID == 222840 {
		verification = "test \"$(od -An -tx1 -N4 /app/project/srcds_linux | tr -d ' \\n')\" = 7f454c46"
	}
	if r.ID == "puck" && r.AppID == 3481440 {
		verification = "test \"$(od -An -tx1 -N4 /app/project/Puck | tr -d ' \\n')\" = 7f454c46"
	}
	if r.ID == "insurgency-sandstorm" && r.AppID == 581330 {
		verification = "test \"$(od -An -tx1 -N4 /app/project/Insurgency/Binaries/Linux/InsurgencyServer-Linux-Shipping | tr -d ' \\n')\" = 7f454c46"
	}
	if r.ID == "operation-harsh-doorstop" && r.AppID == 950900 {
		verification = "test \"$(od -An -tx1 -N4 /app/project/HarshDoorstop/Binaries/Linux/HarshDoorstopServer-Linux-Shipping | tr -d ' \\n')\" = 7f454c46"
	}
	if r.ID == "jc3mp" && r.AppID == 619960 {
		verification = `test "$(od -An -tx1 -N5 /app/project/Server | tr -d ' \n')" = 7f454c4602`
	}
	if r.SteamMod == "cstrike" {
		// HLDS may expose partial depots after one pass. Repeat only this fixed application, then verify the mod.
		updates = "+app_set_config 90 mod cstrike +app_update 90 validate +app_update 90 validate +app_update 90 validate"
		verification = "test -s /app/project/cstrike/dlls/cs.so"
	}
	return fmt.Sprintf(`set -eu
mkdir -p /app/.steamcmd /app/.steam-home /app/project
cp -R /opt/steamcmd/. /app/.steamcmd/
export HOME=/app/.steam-home
/app/.steamcmd/steamcmd.sh +force_install_dir /app/project +login anonymous %s +quit
%s
test -s %s
chmod u+x %s
mkdir -p /app/.steam-home/.steam/sdk64 /app/.steam-home/.steam/sdk32
cp /app/.steamcmd/linux64/steamclient.so /app/.steam-home/.steam/sdk64/steamclient.so
cp /app/.steamcmd/linux32/steamclient.so /app/.steam-home/.steam/sdk32/steamclient.so
%s
`, updates, verification, quotedInstallBinaryPath(r.Binary), quotedInstallBinaryPath(r.Binary), postInstall)
}
