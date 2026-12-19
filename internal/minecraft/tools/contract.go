package tools

type Input struct {
	RequestIDs    []string          `json:"requestIds,omitempty"`
	Revision      string            `json:"revision,omitempty"`
	Values        map[string]string `json:"values,omitempty"`
	Name          string            `json:"name,omitempty"`
	Target        string            `json:"target,omitempty"`
	Source        string            `json:"source,omitempty"`
	Seed          string            `json:"seed,omitempty"`
	Action        string            `json:"action,omitempty"`
	Reason        string            `json:"reason,omitempty"`
	UUID          string            `json:"uuid,omitempty"`
	ContentBase64 string            `json:"contentBase64,omitempty"`
	Enabled       *bool             `json:"enabled,omitempty"`
	Command       string            `json:"command,omitempty"`
	ExtensionPlan *ExtensionPlan    `json:"extensionPlan,omitempty"`
}
type ExtensionFile struct {
	Enabled       *bool  `json:"enabled,omitempty"`
	ProjectID     string `json:"projectId"`
	VersionID     string `json:"versionId"`
	Filename      string `json:"filename"`
	URL           string `json:"url"`
	SHA512        string `json:"sha512"`
	Size          int64  `json:"size"`
	Kind          string `json:"kind"`
	InstalledAt   string `json:"installedAt,omitempty"`
	Destination   string `json:"destination,omitempty"`
	ContentBase64 string `json:"contentBase64,omitempty"`
}
type ExtensionPlan struct {
	Action      string            `json:"action,omitempty"`
	Target      string            `json:"target,omitempty"`
	Engine      string            `json:"engine"`
	GameVersion string            `json:"gameVersion"`
	Files       []ExtensionFile   `json:"files"`
	Remove      []string          `json:"remove"`
	Pack        map[string]string `json:"pack,omitempty"`
}
type Field struct {
	Key       string   `json:"key"`
	Type      string   `json:"type"`
	Category  string   `json:"category"`
	Options   []string `json:"options,omitempty"`
	Min       int      `json:"min,omitempty"`
	Max       int      `json:"max,omitempty"`
	MaxLength int      `json:"maxLength,omitempty"`
}

var Fields = []Field{
	{Key: "motd", Type: "text", Category: "presentation", MaxLength: 1024},
	{Key: "gamemode", Type: "select", Category: "gameplay", Options: []string{"survival", "creative", "adventure", "spectator"}},
	{Key: "difficulty", Type: "select", Category: "gameplay", Options: []string{"peaceful", "easy", "normal", "hard"}},
	{Key: "pvp", Type: "boolean", Category: "gameplay"}, {Key: "allow-flight", Type: "boolean", Category: "gameplay"},
	{Key: "hardcore", Type: "boolean", Category: "gameplay"}, {Key: "spawn-monsters", Type: "boolean", Category: "world"},
	{Key: "generate-structures", Type: "boolean", Category: "world"}, {Key: "white-list", Type: "boolean", Category: "players"}, {Key: "enforce-whitelist", Type: "boolean", Category: "players"},
	{Key: "max-players", Type: "integer", Category: "players", Min: 1, Max: 5000}, {Key: "player-idle-timeout", Type: "integer", Category: "players", Min: 0, Max: 10080},
	{Key: "view-distance", Type: "integer", Category: "performance", Min: 2, Max: 32}, {Key: "simulation-distance", Type: "integer", Category: "performance", Min: 2, Max: 32},
	{Key: "spawn-protection", Type: "integer", Category: "world", Min: 0, Max: 100000},
	{Key: "allow-nether", Type: "boolean", Category: "world"},
	{Key: "spawn-animals", Type: "boolean", Category: "world"},
	{Key: "spawn-npcs", Type: "boolean", Category: "world"},
	{Key: "force-gamemode", Type: "boolean", Category: "gameplay"},
	{Key: "enable-command-block", Type: "boolean", Category: "gameplay"},
	{Key: "allow-cheats", Type: "boolean", Category: "gameplay"},
	{Key: "pause-when-empty-seconds", Type: "integer", Category: "performance", Min: -1, Max: 86400},
	{Key: "max-tick-time", Type: "integer", Category: "performance", Min: -1, Max: 600000},
	{Key: "max-chained-neighbor-updates", Type: "integer", Category: "performance", Min: -1, Max: 10000000},
	{Key: "entity-broadcast-range-percentage", Type: "integer", Category: "performance", Min: 10, Max: 1000},
	{Key: "sync-chunk-writes", Type: "boolean", Category: "performance"},
	{Key: "use-native-transport", Type: "boolean", Category: "performance"},
	{Key: "rate-limit", Type: "integer", Category: "performance", Min: 0, Max: 10000},
	{Key: "network-compression-threshold", Type: "integer", Category: "performance", Min: -1, Max: 65536},
	{Key: "max-world-size", Type: "integer", Category: "world", Min: 1, Max: 29999984},
	{Key: "function-permission-level", Type: "select", Category: "gameplay", Options: []string{"1", "2", "3", "4"}},
	{Key: "hide-online-players", Type: "boolean", Category: "players"},
	{Key: "enforce-secure-profile", Type: "boolean", Category: "players"},
	{Key: "require-resource-pack", Type: "boolean", Category: "presentation"},
	{Key: "resource-pack", Type: "text", Category: "presentation", MaxLength: 2048},
	{Key: "resource-pack-sha1", Type: "text", Category: "presentation", MaxLength: 40},
	{Key: "resource-pack-prompt", Type: "text", Category: "presentation", MaxLength: 1024},
}
var Defaults = map[string]string{"motd": "A Minecraft Server", "gamemode": "survival", "difficulty": "easy", "pvp": "true", "allow-flight": "false", "hardcore": "false", "spawn-monsters": "true", "generate-structures": "true", "white-list": "false", "enforce-whitelist": "false", "max-players": "20", "player-idle-timeout": "0", "view-distance": "10", "simulation-distance": "10", "spawn-protection": "16"}
