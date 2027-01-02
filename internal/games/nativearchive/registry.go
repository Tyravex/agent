// Package nativearchive owns reviewed artifact recipes, never remotely supplied installer code.
package nativearchive

import (
	"embed"
	"encoding/json"
	"errors"
	rageRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/ragecoop"
	tachRuntime "github.com/Tyravex/agent/internal/games/nativearchive/runtime/tachyon"
	"github.com/Tyravex/agent/internal/games/nativeruntime"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed recipes/*.json
var recipesFS embed.FS

//go:embed install.py
var installScript string

//go:embed extraction_zip.py
var zipExtraction string

//go:embed extraction_elf.py
var elfExtraction string

//go:embed extraction_jar.py
var jarExtraction string

//go:embed cs2d_download.py
var cs2dDownload string

//go:embed mta_install.py
var mtaInstaller string

// InstallScript embeds reviewed extraction helpers so the container needs no project imports.
var InstallScript = jarExtraction + "\n" + zipExtraction + "\n" + elfExtraction + "\n" + cs2dDownload + "\n" + mtaInstaller + "\n" + installScript

//go:embed launch.py
var launchScript string

//go:embed configuration/factorio.py
var factorioConfiguration string

//go:embed configuration/kissmp.py
var kissmpConfiguration string

//go:embed configuration/cuberite.py
var cuberiteConfiguration string

//go:embed configuration/beammp.py
var beammpConfiguration string

var stdinSupervisor = nativeruntime.StdinSupervisor

//go:embed beammp_supervisor.py
var beammpSupervisor string

//go:embed configuration/cs2d.py
var cs2dConfiguration string

//go:embed configuration/gtac.py
var gtacConfiguration string

//go:embed configuration/mindustry.py
var mindustryConfiguration string

//go:embed mindustry_supervisor.py
var mindustrySupervisor string

//go:embed configuration/limbo.py
var limboConfiguration string

//go:embed configuration/nanolimbo.py
var nanolimboConfiguration string

//go:embed configuration/impostor.py
var impostorConfiguration string

//go:embed configuration/openmp.py
var openmpConfiguration string

//go:embed configuration/luanti.py
var luantiConfiguration string

//go:embed configuration/sauerbraten.py
var sauerbratenConfiguration string

//go:embed configuration/rimworld-together.py
var rimworldTogetherConfiguration string

//go:embed configuration/multi-theft-auto.py
var mtaConfiguration string

//go:embed mta_supervisor.py
var mtaSupervisor string

//go:embed configuration/clone-hero.py
var cloneHeroConfiguration string

//go:embed configuration/powernukkitx.py
var powernukkitxConfiguration string

//go:embed configuration/openra.py
var openraConfiguration string

//go:embed configuration/openrct2.py
var openrct2Configuration string

//go:embed openrct2_supervisor.py
var openrct2Supervisor string

//go:embed configuration/mcgalaxy.py
var mcgalaxyConfiguration string

//go:embed configuration/mcgalaxy_level.py
var mcgalaxyLevel string

//go:embed configuration/lac-online.py
var lacOnlineConfiguration string

//go:embed configuration/neverwinter-nights-ee.py
var nwnConfiguration string

//go:embed nwn_supervisor.py
var nwnSupervisor string

//go:embed clusterio_supervisor.py
var clusterioSupervisor string

//go:embed configuration/dmp.py
var dmpConfiguration string

//go:embed configuration/assetto.py
var assettoConfiguration string

//go:embed configuration/nzp.py
var nzpConfiguration string

//go:embed configuration/soldat.py
var soldatConfiguration string

//go:embed configuration/teeworlds.py
var teeworldsConfiguration string

//go:embed configuration/supertuxkart.py
var supertuxkartConfiguration string

//go:embed configuration/srb2.py
var srb2Configuration string

// LauncherFor embeds only the selected game's adapters. This keeps Windows process arguments
// below CreateProcess limits and prevents unrelated game modules from entering a service runtime.
func LauncherFor(recipe Recipe) string {
	configuration := ""
	switch recipe.ID {
	case "factorio":
		configuration = factorioConfiguration
	case "clusterio":
		configuration = clusterioSupervisor
	case "dmp":
		configuration = dmpConfiguration + "\n" + stdinSupervisor
	case "assetto-server":
		configuration = assettoConfiguration
	case "nzp":
		configuration = nzpConfiguration
	case "soldat":
		configuration = soldatConfiguration
	case "tachyon":
		return tachRuntime.Launcher
	case "ragecoop":
		// A fixed delegated entry keeps every other game's Windows process
		// arguments unchanged as the catalog grows.
		return rageRuntime.Launcher
	case "teeworlds":
		configuration = teeworldsConfiguration
	case "supertuxkart":
		configuration = supertuxkartConfiguration
	case "srb2":
		configuration = srb2Configuration
	case "kissmp":
		configuration = kissmpConfiguration
	case "cuberite":
		configuration = cuberiteConfiguration
	case "beammp":
		configuration = beammpConfiguration + "\n" + stdinSupervisor + "\n" + beammpSupervisor
	case "cs2d":
		configuration = cs2dConfiguration
	case "gtac":
		configuration = gtacConfiguration
	case "mindustry":
		configuration = mindustryConfiguration + "\n" + mindustrySupervisor
	case "limbo":
		configuration = limboConfiguration + "\n" + stdinSupervisor
	case "nanolimbo":
		configuration = nanolimboConfiguration + "\n" + stdinSupervisor
	case "openmp":
		configuration = openmpConfiguration + "\n" + stdinSupervisor
	case "luanti":
		configuration = luantiConfiguration
	case "sauerbraten":
		configuration = sauerbratenConfiguration
	case "rimworld-together":
		configuration = rimworldTogetherConfiguration
	case "multi-theft-auto":
		configuration = mtaConfiguration + "\n" + mtaSupervisor
	case "clone-hero":
		configuration = cloneHeroConfiguration
	case "powernukkitx":
		configuration = powernukkitxConfiguration + "\n" + stdinSupervisor
	case "mcgalaxy":
		configuration = mcgalaxyLevel + "\n" + mcgalaxyConfiguration
	case "openrct2":
		configuration = openrct2Configuration + "\n" + openrct2Supervisor
	case "openra":
		configuration = openraConfiguration
	case "lac-online":
		configuration = lacOnlineConfiguration
	case "neverwinter-nights-ee":
		configuration = nwnConfiguration + "\n" + strings.Split(stdinSupervisor, "\ndef supervise_application(")[0] + "\n" + nwnSupervisor
	case "impostor":
		configuration = impostorConfiguration
	}
	return normalizeLauncherSource(nativeruntime.BoundedFiles + "\n" + configuration + "\n" + launchScript)
}

// Checkout settings must not change the embedded Python payload or its process-argument budget.
func normalizeLauncherSource(source string) string {
	return strings.ReplaceAll(source, "\r\n", "\n")
}

const BaseImage = nativeruntime.BaseImage
const RuntimeImage = nativeruntime.Image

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
	Required bool     `json:"required,omitempty"`
	Secret   bool     `json:"secret"`
	MaxBytes int      `json:"maxBytes"`
	Choices  []string `json:"choices,omitempty"`
	Min      *int     `json:"min,omitempty"`
	Max      *int     `json:"max,omitempty"`
}
type Artifact struct {
	URL              string `json:"url"`
	MainClass        string `json:"mainClass,omitempty"`
	SHA256           string `json:"sha256"`
	Bytes            int64  `json:"bytes"`
	Format           string `json:"format"`
	MaxEntries       int    `json:"maxEntries"`
	MaxUnpackedBytes int64  `json:"maxUnpackedBytes"`
}
type Recipe struct {
	DotnetMajor           int        `json:"dotnetMajor,omitempty"`
	JavaMajor             int        `json:"javaMajor,omitempty"`
	Init                  bool       `json:"init,omitempty"`
	ConsoleInput          bool       `json:"consoleInput,omitempty"`
	Terminal              bool       `json:"terminal,omitempty"`
	ID                    string     `json:"id"`
	EggKey                string     `json:"eggKey"`
	Name                  string     `json:"name"`
	MemoryMB              int64      `json:"memoryMb"`
	DiskMB                int64      `json:"diskMb"`
	Binary                string     `json:"binary"`
	Directory             string     `json:"directory"`
	Args                  []string   `json:"args"`
	Ports                 []Port     `json:"ports"`
	Variables             []Variable `json:"variables"`
	StopCommand           string     `json:"stopCommand,omitempty"`
	StopSignal            string     `json:"stopSignal"`
	InstallTimeoutSeconds int        `json:"installTimeoutSeconds,omitempty"`
	StopTimeoutSeconds    int        `json:"stopTimeoutSeconds"`
	ReadySaveDirectory    string     `json:"readySaveDirectory,omitempty"`
	ReadyPattern          string     `json:"readyPattern"`
	Upstream              string     `json:"upstream"`
	Artifact              Artifact   `json:"artifact"`
	SupportArtifact       *Artifact  `json:"supportArtifact,omitempty"`
	ConfigurationArtifact *Artifact  `json:"configurationArtifact,omitempty"`
}

var recipes = load()

func load() map[string]Recipe {
	result := map[string]Recipe{}
	entries, err := recipesFS.ReadDir("recipes")
	if err != nil {
		panic(err)
	}
	for _, entry := range entries {
		data, err := recipesFS.ReadFile("recipes/" + entry.Name())
		if err != nil {
			panic(err)
		}
		var recipe Recipe
		if json.Unmarshal(data, &recipe) != nil || recipe.ID == "" || recipe.EggKey == "" || (recipe.Artifact.Format != "tar.bz2" && recipe.Artifact.Format != "tar.xz" && recipe.Artifact.Format != "zip" && recipe.Artifact.Format != "tar.gz" && recipe.Artifact.Format != "elf" && recipe.Artifact.Format != "jar" && !(recipe.ID == "srb2" && recipe.Artifact.Format == "embedded-source")) || len(recipe.Ports) == 0 || len(recipe.Ports) > 8 || recipe.Artifact.Bytes < 1 || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(recipe.Artifact.SHA256) {
			panic("invalid compiled native archive recipe")
		}
		if recipe.InstallTimeoutSeconds != 0 && (recipe.InstallTimeoutSeconds < 900 || recipe.InstallTimeoutSeconds > 7200) {
			panic("invalid compiled native install budget")
		}
		// Shutdown commands are selected only by compiled application identity.
		stopCommands := map[string]string{"limbo": "stop", "nanolimbo": "stop", "openmp": "exit", "beammp": "exit", "mindustry": "exit", "rimworld-together": "quit", "multi-theft-auto": "shutdown", "powernukkitx": "stop", "openrct2": "quit", "neverwinter-nights-ee": "quit", "mcgalaxy": "/shutdown 1", "dmp": "/shutdown", "nzp": "quit", "srb2": "quit", "supertuxkart": "quit", "teeworlds": "shutdown", "ragecoop": "shutdown", "tachyon": "/exit"}
		if recipe.StopCommand != "" && (!recipe.ConsoleInput || stopCommands[recipe.ID] != recipe.StopCommand) {
			panic("unreviewed native shutdown command")
		}
		if recipe.ConfigurationArtifact != nil && recipe.ID != "multi-theft-auto" {
			panic("unreviewed configuration artifact")
		}
		if recipe.JavaMajor != 0 && ((recipe.ID != "mindustry" && recipe.ID != "limbo" && recipe.ID != "nanolimbo" && recipe.ID != "powernukkitx" && recipe.ID != "tachyon") || recipe.JavaMajor != 21 || recipe.Artifact.Format != "jar") {
			panic("unreviewed Java runtime")
		}
		mainClasses := map[string]string{"limbo": "com.loohp.limbo.Limbo", "nanolimbo": "ua.nanit.limbo.NanoLimbo", "powernukkitx": "org.powernukkitx.JarStart", "tachyon": "tk.spgames.spaceteamserver.Main"}
		if recipe.Artifact.MainClass != "" && mainClasses[recipe.ID] != recipe.Artifact.MainClass {
			panic("unreviewed Java entrypoint")
		}
		if recipe.DotnetMajor != 0 && ((recipe.ID != "impostor" && recipe.ID != "openra" && recipe.ID != "mcgalaxy" && recipe.ID != "dmp" && recipe.ID != "ragecoop") || recipe.DotnetMajor != 10 || (recipe.ID == "impostor" && recipe.Artifact.Format != "tar.gz") || (recipe.ID == "openra" && recipe.Artifact.Format != "tar.bz2") || (recipe.ID == "mcgalaxy" && recipe.Artifact.Format != "tar.gz") || ((recipe.ID == "dmp" || recipe.ID == "ragecoop") && recipe.Artifact.Format != "zip") || recipe.JavaMajor != 0) {
			panic("unreviewed .NET runtime")
		}
		if _, duplicate := result[recipe.EggKey]; duplicate {
			panic("duplicate compiled recipe")
		}
		result[recipe.EggKey] = recipe
	}
	return result
}

// InstallTimeout is compiled recipe policy; an incoming payload cannot extend it.
func (r Recipe) InstallTimeout() time.Duration {
	if r.InstallTimeoutSeconds != 0 {
		return time.Duration(r.InstallTimeoutSeconds) * time.Second
	}
	return 15 * time.Minute
}
func Lookup(key string) (Recipe, bool) { recipe, ok := recipes[key]; return recipe, ok }
func All() []Recipe {
	result := []Recipe{}
	for _, r := range recipes {
		result = append(result, r)
	}
	return result
}
func Capability(r Recipe) string { return "service.native-archive." + r.ID + ".v1" }
func (r Recipe) LastPort() int {
	maximum := 0
	for _, p := range r.Ports {
		if p.HostOffset > maximum {
			maximum = p.HostOffset
		}
	}
	return 65535 - maximum
}
func (r Recipe) Environment(values map[string]string) (map[string]string, error) {
	result := map[string]string{}
	for _, field := range r.Variables {
		value, ok := values[field.Name]
		if !ok {
			value = field.Default
		}
		if field.Required && value == "" || len(value) > field.MaxBytes || strings.ContainsAny(value, "\r\n\x00") {
			return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
		}
		if field.Min != nil || field.Max != nil {
			n, err := strconv.Atoi(value)
			if err != nil || !regexp.MustCompile(`^[0-9]+$`).MatchString(value) || field.Min != nil && n < *field.Min || field.Max != nil && n > *field.Max {
				return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
			}
		}
		if len(field.Choices) > 0 {
			found := false
			for _, choice := range field.Choices {
				found = found || value == choice
			}
			if !found {
				return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
			}
		}
		result[field.Name] = value
	}
	for key := range values {
		if _, ok := result[key]; !ok {
			return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
		}
	}
	if r.ID == "assaultcube" && ((result["SERVER_KEY"] != "" && !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(result["SERVER_KEY"])) || (result["LAN_ONLY"] == "false" && result["SERVER_KEY"] == "")) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "factorio" && result["LAN_ONLY"] == "false" && (result["FACTORIO_USERNAME"] == "" || result["FACTORIO_TOKEN"] == "") {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "beammp" && ((result["AUTH_KEY"] != "" && !regexp.MustCompile(`^[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`).MatchString(result["AUTH_KEY"])) || (result["LAN_ONLY"] == "false" && result["AUTH_KEY"] == "")) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "cs2d" && regexp.MustCompile(`[\x00-\x1f\x7f";\\]`).MatchString(result["SERVER_NAME"]) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "luanti" && (regexp.MustCompile(`[\x00-\x1f\x7f\x{0085}\x{2028}\x{2029}]`).MatchString(result["SERVER_NAME"]) || strings.Contains(result["SERVER_NAME"], `"""`) || strings.TrimSpace(result["SERVER_NAME"]) == "{") {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "sauerbraten" && (result["SERVER_NAME"] == "" || regexp.MustCompile(`[\x00-\x1f\x7f\x{0085}\x{2028}\x{2029}^"$@;\[\]()]`).MatchString(result["SERVER_NAME"]) || (result["ADMIN_PASSWORD"] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{16,64}$`).MatchString(result["ADMIN_PASSWORD"]))) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "rimworld-together" && (strings.TrimSpace(result["SERVER_NAME"]) == "" || len([]byte(result["JOIN_PASSWORD"])) < 12) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "multi-theft-auto" && strings.TrimSpace(result["SERVER_NAME"]) == "" {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "clone-hero" && strings.TrimSpace(result["SERVER_NAME"]) == "" {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "mindustry" && regexp.MustCompile(`[\x00-\x1f\x7f,]`).MatchString(result["SERVER_NAME"]) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "powernukkitx" && (result["ACCEPT_LICENSE"] != "true" || strings.TrimSpace(result["SERVER_NAME"]) == "") {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "openra" && (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) || (result["JOIN_PASSWORD"] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(result["JOIN_PASSWORD"]))) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "openrct2" && (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) || (result["JOIN_PASSWORD"] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(result["JOIN_PASSWORD"]))) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "mcgalaxy" && (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,47}$`).MatchString(result["SERVER_NAME"]) || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`).MatchString(result["WORLD_NAME"])) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "lac-online" {
		if err := validateLACOnlineEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "neverwinter-nights-ee" {
		if err := validateNWNEnvironment(result); err != nil {
			return nil, err
		}
	}
	if r.ID == "clusterio" {
		if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) || result["LAN_ONLY"] == "false" && (result["FACTORIO_USERNAME"] == "" || result["FACTORIO_TOKEN"] == "") {
			return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
		}
	}
	if r.ID == "dmp" && !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "assetto-server" && (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,79}$`).MatchString(result["TRACK_NAME"]) || (result["TRACK_LAYOUT"] != "" && !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,79}$`).MatchString(result["TRACK_LAYOUT"])) || (result["JOIN_PASSWORD"] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(result["JOIN_PASSWORD"]))) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "nzp" && (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) || !regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`).MatchString(result["MAP_NAME"])) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "soldat" {
		if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) {
			return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
		}
		for _, key := range []string{"ADMIN_PASSWORD", "JOIN_PASSWORD"} {
			if (key == "ADMIN_PASSWORD" || result[key] != "") && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{16,64}$`).MatchString(result[key]) {
				return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
			}
		}
	}
	if r.ID == "tachyon" {
		for _, key := range []string{"AUTOSAVE_SECONDS", "LEVEL_TIMEOUT_SECONDS"} {
			if !regexp.MustCompile(`^[1-9][0-9]{1,3}$`).MatchString(result[key]) {
				return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
			}
		}
	}
	if r.ID == "ragecoop" {
		if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) || !regexp.MustCompile(`^(?:[1-9]|[1-5][0-9]|6[0-4])$`).MatchString(result["MAX_PLAYERS"]) {
			return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
		}
		for _, key := range []string{"DESCRIPTION", "WELCOME_MESSAGE"} {
			if strings.TrimSpace(result[key]) != result[key] || regexp.MustCompile(`[\x00-\x1f\x7f]`).MatchString(result[key]) {
				return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
			}
		}
	}
	if r.ID == "teeworlds" && (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) || !regexp.MustCompile(`^(?:[1-9]|1[0-6])$`).MatchString(result["MAX_PLAYERS"]) || result["JOIN_PASSWORD"] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,31}$`).MatchString(result["JOIN_PASSWORD"]) || result["GAME_MODE"] == "ctf" && result["MAP_NAME"] == "dm1") {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "supertuxkart" && (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) || result["JOIN_PASSWORD"] != "" && !regexp.MustCompile(`^[A-Za-z0-9._~+/-]{12,64}$`).MatchString(result["JOIN_PASSWORD"])) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	if r.ID == "srb2" && (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}$`).MatchString(result["SERVER_NAME"]) || !regexp.MustCompile(`^map[0-9a-z]{2}$`).MatchString(result["MAP_NAME"])) {
		return nil, errors.New("NATIVE_GAME_CONFIGURATION_INVALID")
	}
	return result, nil
}
