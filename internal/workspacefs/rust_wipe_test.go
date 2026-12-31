package workspacefs

import (
	"os"
	"path/filepath"
	"testing"
)

func rustWipeFixture(t *testing.T) (string, string) {
	t.Helper()
	data := t.TempDir()
	backups := t.TempDir()
	directory := filepath.Join(data, "project", "server", "tyravex")
	if err := os.MkdirAll(filepath.Join(directory, "cfg"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"proceduralmap.1000.1234.291.map", "proceduralmap.1000.1234.291.sav", "proceduralmap.1000.1234.291.sav.1", "player.blueprints.5.db", "player.tokens.db", "users.cfg", "bans.cfg", "cfg/server.cfg"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("fixture-"+name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return data, backups
}
func TestRustWipeCreatesRestorableBackupAndRetainsIdentity(t *testing.T) {
	for _, scope := range []string{"map", "map-and-blueprints"} {
		t.Run(scope, func(t *testing.T) {
			data, backups := rustWipeFixture(t)
			result, err := Run(data, backups, Request{Operation: "rust.wipe", MaxBytes: 1048576, Args: Args{Path: scope, Force: true}})
			if err != nil {
				t.Fatal(err)
			}
			if result["verified"] != true {
				t.Fatal("unverified wipe")
			}
			entry := result["backup"].(Backup)
			directory := filepath.Join(data, "project", "server", "tyravex")
			for _, name := range []string{"player.tokens.db", "users.cfg", "bans.cfg", "cfg/server.cfg"} {
				if _, err := os.Stat(filepath.Join(directory, name)); err != nil {
					t.Fatal("identity data removed", name)
				}
			}
			_, blueprintErr := os.Stat(filepath.Join(directory, "player.blueprints.5.db"))
			if (scope == "map") != (blueprintErr == nil) {
				t.Fatal("incorrect blueprint scope")
			}
			if _, err := os.Stat(filepath.Join(directory, "proceduralmap.1000.1234.291.sav")); !os.IsNotExist(err) {
				t.Fatal("map was not removed")
			}
			if _, err := Run(data, backups, Request{Operation: "backup.restore", MaxBytes: 1048576, Args: Args{BackupID: entry.ID}}); err != nil {
				t.Fatal(err)
			}
			restored, err := os.ReadFile(filepath.Join(directory, "proceduralmap.1000.1234.291.sav"))
			if err != nil || string(restored) != "fixture-proceduralmap.1000.1234.291.sav" {
				t.Fatal("verified backup did not restore original map")
			}
		})
	}
}
func TestRustWipeRefusesMissingConsentUnsafeScopeAndBackupFailure(t *testing.T) {
	for _, args := range []Args{{Path: "map"}, {Path: "../../", Force: true}, {Path: "map-and-blueprints", Force: true}} {
		t.Run(args.Path, func(t *testing.T) {
			data, backups := rustWipeFixture(t)
			limit := int64(1048576)
			if args.Path == "map-and-blueprints" {
				limit = 1
			}
			if _, err := Run(data, backups, Request{Operation: "rust.wipe", MaxBytes: limit, Args: args}); err == nil {
				t.Fatal("unsafe wipe accepted")
			}
			if _, err := os.Stat(filepath.Join(data, "project", "server", "tyravex", "proceduralmap.1000.1234.291.sav")); err != nil {
				t.Fatal("failed wipe changed map")
			}
		})
	}
}
