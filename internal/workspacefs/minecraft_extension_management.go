package workspacefs

import (
	"encoding/json"
	"errors"
	mc "github.com/Tyravex/agent/internal/minecraft/tools"
	"os"
	"path"
	"strings"
	"time"
)

type minecraftLocalExtension struct {
	Path      string `json:"path"`
	Filename  string `json:"filename"`
	Kind      string `json:"kind"`
	Size      int64  `json:"size"`
	Enabled   bool   `json:"enabled"`
	Managed   bool   `json:"managed"`
	ProjectID string `json:"projectId,omitempty"`
	VersionID string `json:"versionId,omitempty"`
}

func installedExtensionPath(file mc.ExtensionFile) (string, error) {
	name, err := extensionPath(file)
	if err == nil && file.Enabled != nil && !*file.Enabled && file.Kind != "config" {
		name += ".disabled"
	}
	return name, err
}

// Management shares the installation journal and verified backup in the agent manager.
// Only exact JARs present in the current inventory may be renamed or retired.
func manageMinecraftExtension(root *os.Root, plan *mc.ExtensionPlan, snapshot map[string]any) (result map[string]any, err error) {
	if len(plan.Files) != 0 || (plan.Action != "REMOVE" && plan.Action != "ENABLE" && plan.Action != "DISABLE") {
		return nil, errors.New("MC_EXTENSION_PLAN_INVALID")
	}
	if plan.Action == "REMOVE" {
		if len(plan.Remove) != 1 || plan.Remove[0] != plan.Target {
			return nil, errors.New("MC_EXTENSION_PLAN_INVALID")
		}
	} else if len(plan.Remove) != 0 {
		return nil, errors.New("MC_EXTENSION_PLAN_INVALID")
	}
	files, ok := snapshot["localFiles"].([]minecraftLocalExtension)
	if !ok {
		return nil, errors.New("MC_EXTENSION_PLAN_INVALID")
	}
	var selected *minecraftLocalExtension
	for index := range files {
		if files[index].Path == plan.Target {
			selected = &files[index]
			break
		}
	}
	if selected == nil || selected.Kind != extensionKindForEngine(plan.Engine) {
		return nil, errors.New("MC_EXTENSION_FILE_MISSING")
	}
	if (plan.Action == "ENABLE" && selected.Enabled) || (plan.Action == "DISABLE" && !selected.Enabled) {
		return nil, errors.New("MC_EXTENSION_UP_TO_DATE")
	}
	target := ""
	if plan.Action == "ENABLE" {
		target = strings.TrimSuffix(selected.Path, ".disabled")
	}
	if plan.Action == "DISABLE" {
		target = selected.Path + ".disabled"
	}
	if target != "" {
		if _, e := root.Lstat(target); !os.IsNotExist(e) {
			return nil, errors.New("MC_EXTENSION_UNMANAGED_CONFLICT")
		}
	}
	ledger, err := readExtensionLedger(root)
	if err != nil {
		return nil, err
	}
	stage := ".tyravex-extension-" + randomID()
	if err = root.Mkdir(stage, 0700); err != nil {
		return nil, err
	}
	staged := path.Join(stage, "old")
	defer func() {
		if err == nil || err.Error() != "MC_OUTCOME_UNKNOWN" {
			_ = root.RemoveAll(stage)
		}
	}()
	if err = check(root, selected.Path, false, false); err != nil {
		return nil, err
	}
	if err = root.Rename(selected.Path, staged); err != nil {
		return nil, err
	}
	location := staged
	committed := false
	defer func() {
		if !committed {
			if e := root.Rename(location, selected.Path); e != nil {
				err = errors.New("MC_OUTCOME_UNKNOWN")
			}
		}
	}()
	if target != "" {
		if err = check(root, target, true, false); err != nil {
			return nil, err
		}
		if err = root.Rename(staged, target); err != nil {
			return nil, err
		}
		location = target
	}
	next := []mc.ExtensionFile{}
	for _, entry := range ledger.Installed {
		name, _ := installedExtensionPath(entry)
		if name == selected.Path {
			if plan.Action == "REMOVE" {
				continue
			}
			enabled := plan.Action == "ENABLE"
			entry.Enabled = &enabled
		}
		next = append(next, entry)
	}
	ledger.Installed = next
	at := time.Now().UTC().Format(time.RFC3339)
	ledger.History = append([]minecraftExtensionHistory{{At: at, Action: plan.Action, Filenames: []string{selected.Path}, ProjectIDs: []string{selected.ProjectID}}}, ledger.History...)
	if len(ledger.History) > 100 {
		ledger.History = ledger.History[:100]
	}
	encoded, err := json.Marshal(ledger)
	if err != nil {
		return nil, err
	}
	if err = mcAtomic(root, minecraftExtensionLedgerName, encoded); err != nil {
		return nil, err
	}
	committed = true
	return map[string]any{"action": plan.Action, "target": selected.Path, "restartRequired": true}, nil
}
