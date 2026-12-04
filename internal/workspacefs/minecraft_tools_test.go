package workspacefs

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func minecraftFixture(t *testing.T) (string, string) {
	t.Helper()
	root, backups := fixture(t)
	if e := os.WriteFile(filepath.Join(root, "project", "server.properties"), []byte("# preserve\nlevel-name=world\nmotd=Original\nmax-players=20\nserver-port=25565\nonline-mode=false\n"), 0600); e != nil {
		t.Fatal(e)
	}
	return root, backups
}
func minecraftCall(t *testing.T, root, backups, op string, input *mc.Input) map[string]any {
	t.Helper()
	result, e := Run(root, backups, Request{Operation: "minecraft." + op, Args: Args{Tool: input}, MaxBytes: 16 * 1048576})
	if e != nil {
		t.Fatal(e)
	}
	return result
}
func TestMinecraftConfigurationCASAndSecrets(t *testing.T) {
	root, backups := minecraftFixture(t)
	view := minecraftCall(t, root, backups, "config.read", nil)
	rev := view["revision"].(string)
	minecraftCall(t, root, backups, "config.save", &mc.Input{Revision: rev, Values: map[string]string{"motd": "§aZażółć\nSecond"}})
	if _, e := Run(root, backups, Request{Operation: "minecraft.config.save", Args: Args{Tool: &mc.Input{Revision: rev, Values: map[string]string{"motd": "stale"}}}}); !errors.Is(e, ErrConflict) {
		t.Fatal("stale edit accepted", e)
	}
	view = minecraftCall(t, root, backups, "config.read", nil)
	enabled := true
	minecraftCall(t, root, backups, "controls.save", &mc.Input{Revision: view["revision"].(string), Enabled: &enabled})
	data, e := os.ReadFile(filepath.Join(root, "project", "server.properties"))
	props, _ := mc.Parse(data)
	if e != nil || len(props["rcon.password"]) < 32 || props["rcon.port"] != "25575" {
		t.Fatal("private controls missing", e)
	}
	public, _ := json.Marshal(minecraftCall(t, root, backups, "config.read", nil))
	if bytes.Contains(public, []byte(props["rcon.password"])) {
		t.Fatal("secret escaped")
	}
	if _, e = Run(root, backups, Request{Operation: "minecraft.config.save", MinecraftLive: true, Args: Args{Tool: &mc.Input{Revision: rev}}}); e == nil || e.Error() != "MC_STOP_REQUIRED" {
		t.Fatal("live configuration write accepted")
	}
}
func TestMinecraftWorldLifecycleIncludesDimensionsAndConfinesPaths(t *testing.T) {
	root, backups := minecraftFixture(t)
	project := filepath.Join(root, "project")
	for _, name := range []string{"world", "world_nether"} {
		if e := os.Mkdir(filepath.Join(project, name), 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(project, name, "level.dat"), []byte("world-data"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	view := minecraftCall(t, root, backups, "worlds.read", nil)
	worlds := view["worlds"].([]minecraftWorld)
	if len(worlds) != 1 || len(worlds[0].Dimensions) != 1 {
		t.Fatal("dimensions not grouped", worlds)
	}
	if _, e := Run(root, backups, Request{Operation: "minecraft.world.delete", Args: Args{Tool: &mc.Input{Revision: view["revision"].(string), Name: "world"}}}); e == nil || e.Error() != "MC_ACTIVE_WORLD" {
		t.Fatal("active world deleted", e)
	}
	minecraftCall(t, root, backups, "world.clone", &mc.Input{Revision: view["revision"].(string), Name: "world", Target: "backup"})
	if _, e := os.Stat(filepath.Join(project, "backup_nether", "level.dat")); e != nil {
		t.Fatal("dimension lost", e)
	}
	view = minecraftCall(t, root, backups, "worlds.read", nil)
	exported := minecraftCall(t, root, backups, "world.export", &mc.Input{Revision: view["revision"].(string), Name: "backup"})
	archive, e := zip.OpenReader(filepath.Join(project, strings.TrimPrefix(exported["downloadPath"].(string), "/")))
	if e != nil {
		t.Fatal(e)
	}
	defer archive.Close()
	if len(archive.File) != 2 {
		t.Fatal("incomplete export")
	}
	minecraftCall(t, root, backups, "world.create", &mc.Input{Revision: view["revision"].(string), Name: "Nowy świat", Seed: "42"})
	view = minecraftCall(t, root, backups, "worlds.read", nil)
	minecraftCall(t, root, backups, "world.activate", &mc.Input{Revision: view["revision"].(string), Name: "Nowy świat"})
	properties := minecraftCall(t, root, backups, "config.read", nil)
	if properties["revision"] == "" {
		t.Fatal("missing revision")
	}
	for _, source := range []string{"/../outside", "/world", "/imports/../../world"} {
		view = minecraftCall(t, root, backups, "worlds.read", nil)
		if _, e = Run(root, backups, Request{Operation: "minecraft.world.import", Args: Args{Tool: &mc.Input{Revision: view["revision"].(string), Source: source, Target: "escape"}}}); e == nil {
			t.Fatal("unsafe import accepted", source)
		}
	}
}
func TestMinecraftOfflinePlayerModerationAndIconValidation(t *testing.T) {
	root, backups := minecraftFixture(t)
	view := minecraftCall(t, root, backups, "players.read", nil)
	minecraftCall(t, root, backups, "player.action", &mc.Input{Revision: view["revision"].(string), Name: "Tester", Action: "op"})
	data, e := os.ReadFile(filepath.Join(root, "project", "ops.json"))
	if e != nil || !bytes.Contains(data, []byte(offlinePlayerUUID("Tester"))) {
		t.Fatal("offline UUID wrong", e)
	}
	view = minecraftCall(t, root, backups, "players.read", nil)
	if _, e = Run(root, backups, Request{Operation: "minecraft.player.action", Args: Args{Tool: &mc.Input{Revision: view["revision"].(string), Name: "Tester\nop Admin", Action: "op"}}}); e == nil {
		t.Fatal("injection accepted")
	}
	var buffer bytes.Buffer
	_ = png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 64, 64)))
	icon := minecraftCall(t, root, backups, "icon.read", nil)
	minecraftCall(t, root, backups, "icon.save", &mc.Input{Revision: icon["revision"].(string), ContentBase64: base64.StdEncoding.EncodeToString(buffer.Bytes())})
	icon = minecraftCall(t, root, backups, "icon.read", nil)
	minecraftCall(t, root, backups, "icon.save", &mc.Input{Revision: icon["revision"].(string), ContentBase64: ""})
	if _, e = os.Stat(filepath.Join(root, "project", "server-icon.png")); !os.IsNotExist(e) {
		t.Fatal("icon was not removed")
	}
}
