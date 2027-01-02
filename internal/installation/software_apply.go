package installation

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/Tyravex/agent/internal/software"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"github.com/Tyravex/agent/internal/workspacefs"
)

func (m *Manager) softwareVolume(ctx context.Context, id string) error {
	output, e := m.command(ctx, "volume", "inspect", "--format", "{{json .Labels}}", volumeName(id))
	if e != nil {
		return e
	}
	var labels map[string]string
	if json.Unmarshal([]byte(output), &labels) != nil || labels["dev.tyravex.managed"] != "true" || labels["dev.tyravex.node"] != m.nodeID || labels["dev.tyravex.service"] != id {
		return errors.New("SOFTWARE_OWNERSHIP_MISMATCH")
	}
	return nil
}
func (m *Manager) softwareFingerprint(payload protocol.ServiceInstallPayloadV2, values map[string]string) string {
	payload.JobID = ""
	data, _ := json.Marshal(struct {
		Configuration protocol.ServiceInstallPayloadV2
		Environment   map[string]string
	}{payload, values})
	hash := hmac.New(sha256.New, []byte(m.token))
	hash.Write(data)
	return hex.EncodeToString(hash.Sum(nil))
}
func (m *Manager) softwareContainer(ctx context.Context, id string) (bool, error) {
	list, e := m.command(ctx, "container", "ls", "--all", "--filter", "name=^/"+containerName(id)+"$", "--format", "{{.Names}}")
	if e != nil {
		return false, e
	}
	if strings.TrimSpace(list) == "" {
		return false, nil
	}
	if e = m.ownedContainer(ctx, id); e != nil {
		return false, e
	}
	return true, nil
}
func (m *Manager) applySoftware(ctx context.Context, state State, request protocol.WorkspaceRequest) (protocol.WorkspaceResult, error) {
	fail := func(code string) (protocol.WorkspaceResult, error) {
		return protocol.WorkspaceResult{OK: false, Error: code, Data: map[string]any{"planId": request.Args.PlanID}}, nil
	}
	plan := request.Args.Plan
	if plan == nil || !protocol.ValidWorkspaceID(request.Args.PlanID) || plan.FormatVersion != 1 {
		return fail("SOFTWARE_PLAN_INVALID")
	}
	var payload, before protocol.ServiceInstallPayloadV2
	if json.Unmarshal(plan.Payload, &payload) != nil || json.Unmarshal(plan.Before, &before) != nil || protocol.ValidateServiceInstallPayloadV2(payload) != nil || payload.ServiceID != state.ServiceID || payload.NodeID != m.nodeID || payload.JobID != request.Args.PlanID || before.ServiceID != state.ServiceID || before.NodeID != m.nodeID {
		return fail("SOFTWARE_PLAN_INVALID")
	}
	action := plan.Input.Action
	if state.MinecraftPending != "" {
		return fail("MC_RECOVERY_REQUIRED")
	}
	if action != "CHANGE" && action != "REINSTALL" && action != "RESET" && action != "RESTORE" && action != "ADOPT" {
		return fail("SOFTWARE_PLAN_INVALID")
	}
	if action == "ADOPT" && (plan.Input.Target.Management != "CUSTOM" || payload.Project.Kind != "minecraft" || plan.Input.StartAfter) {
		return fail("SOFTWARE_PLAN_INVALID")
	}
	if action == "RESET" && payload.Project.Kind == "files" && plan.Input.StartAfter {
		return fail("SOFTWARE_EMPTY_START_UNAVAILABLE")
	}
	if (action == "RESET") == plan.KeepsData || plan.Input.Target.EggID != payload.Egg.ID || payload.Project.Kind != state.Configuration.Project.Kind || payload.Resources != state.Configuration.Resources {
		return fail("SOFTWARE_PLAN_INVALID")
	}
	if state.SoftwarePending != "" && action != "RESTORE" {
		return fail("SOFTWARE_RECOVERY_REQUIRED")
	}
	if existing, e := m.loadSoftware(request.Args.PlanID, state.ServiceID); e == nil {
		if existing.Status == "COMPLETED" || existing.Status == "FAILED" {
			return existing.Result, nil
		}
		return fail("SOFTWARE_RECOVERY_REQUIRED")
	} else if !os.IsNotExist(e) {
		return fail("SOFTWARE_JOURNAL_INVALID")
	}
	if action != "RESTORE" && before.Egg != state.Configuration.Egg && !sameRecipeExceptEggRevision(before, *state.Configuration) {
		return fail("SOFTWARE_CONFIG_CHANGED")
	}
	if e := m.softwareVolume(ctx, state.ServiceID); e != nil {
		return fail("SOFTWARE_OWNERSHIP_MISMATCH")
	}
	exists, e := m.softwareContainer(ctx, state.ServiceID)
	if e != nil || !exists && action != "RESTORE" {
		return fail("SOFTWARE_OWNERSHIP_MISMATCH")
	}
	if exists {
		software.Report(ctx, "STOPPING", 10)
		if e = m.Stop(ctx, state.ServiceID); e != nil {
			return fail("SOFTWARE_STOP_FAILED")
		}
	}
	selected := map[string]string{}
	for _, v := range payload.Variables {
		value := request.Args.Environment[v.Key]
		if v.Required && value == "" || strings.ContainsAny(value, "\r\n\x00") {
			return fail("SOFTWARE_ENVIRONMENT_INVALID")
		}
		if value != "" {
			selected[v.Key] = value
		}
	}
	journal := softwareJournal{PlanID: request.Args.PlanID, ServiceID: state.ServiceID, NodeID: m.nodeID, Status: "EXECUTING", Before: state}
	helper := func(operation string, extra workspacefs.Request) (protocol.WorkspaceResult, error) {
		extra.Operation = operation
		extra.MaxBytes = state.DiskMB * 1048576
		return m.workspaceHelper(ctx, payload, request.RequestID, extra)
	}
	if action != "ADOPT" {
		software.Report(ctx, "BACKUP", 20)
		result, e := helper("backup.create", workspacefs.Request{FullVolume: true})
		if e != nil || !result.OK {
			return fail("SOFTWARE_BACKUP_FAILED")
		}
		record, ok := result.Data["backup"].(map[string]any)
		if !ok {
			return fail("SOFTWARE_BACKUP_FAILED")
		}
		id, _ := record["id"].(string)
		if !protocol.ValidWorkspaceID(id) {
			return fail("SOFTWARE_BACKUP_FAILED")
		}
		journal.BackupID = id
		result, e = helper("backup.verify", workspacefs.Request{FullVolume: true, Args: workspacefs.Args{BackupID: id}})
		if e != nil || !result.OK {
			return fail("SOFTWARE_BACKUP_FAILED")
		}
	}
	if e = m.saveSoftware(journal); e != nil {
		return fail("SOFTWARE_JOURNAL_FAILED")
	}
	if e = m.updateState(state.ServiceID, func(s *State) error { s.SoftwarePending = journal.PlanID; return nil }); e != nil {
		return fail("SOFTWARE_JOURNAL_FAILED")
	}
	mutated := false
	finishFailure := func(code string) (protocol.WorkspaceResult, error) {
		journal.Status = "FAILED"
		journal.Result = protocol.WorkspaceResult{OK: false, Error: code, Data: map[string]any{"planId": journal.PlanID, "backupId": journal.BackupID, "recoveryRequired": mutated || state.SoftwarePending != ""}}
		_ = m.saveSoftware(journal)
		if !mutated {
			previous := state
			if previous.SoftwarePending == "" {
				previous.SoftwareLast = journal.PlanID
			}
			_ = m.setState(previous)
		}
		return journal.Result, nil
	}
	next := state
	next.Configuration = &payload
	next.Image = payload.Runtime.Image
	next.Commit = payload.Project.Commit
	next.SoftwareSourceRevision++
	next.SoftwareIdentity = nil
	next.Fingerprint = m.softwareFingerprint(payload, selected)
	next.SoftwarePending = ""
	next.SoftwareLast = journal.PlanID
	next.Prepared = true
	if action == "RESTORE" {
		software.Report(ctx, "RESTORING", 60)
		previous, e := m.loadSoftware(plan.RestoreOperationID, state.ServiceID)
		if e != nil || previous.BackupID == "" || previous.Before.Configuration == nil {
			return finishFailure("SOFTWARE_BACKUP_REQUIRED")
		}
		mutated = true
		if exists {
			if _, e = m.command(ctx, "container", "rm", containerName(state.ServiceID)); e != nil {
				return finishFailure("SOFTWARE_RUNTIME_FAILED")
			}
		}
		result, e := helper("backup.restore", workspacefs.Request{FullVolume: true, SkipSafetyBackup: true, Args: workspacefs.Args{BackupID: previous.BackupID}})
		if e != nil || !result.OK {
			return finishFailure("SOFTWARE_RESTORE_FAILED")
		}
		next = previous.Before
		next.Configuration = &payload
		next.SoftwareSourceRevision = state.SoftwareSourceRevision + 1
		next.SoftwareIdentity = nil
		next.SoftwarePending = ""
		next.SoftwareLast = journal.PlanID
		next.Fingerprint = m.softwareFingerprint(payload, selected)
	} else if action == "ADOPT" {
		if plan.Input.Target.Management != "CUSTOM" || payload.Project.Kind != "minecraft" || plan.Input.StartAfter {
			return finishFailure("SOFTWARE_PLAN_INVALID")
		}
	} else {
		if plan.Input.Target.Management != "MANAGED" {
			return finishFailure("SOFTWARE_PLAN_INVALID")
		}
		if payload.Project.Kind == "minecraft" {
			engine := plan.Input.Target.Engine
			if engine != "vanilla" && engine != "paper" && engine != "folia" && engine != "canvas" && engine != "spongevanilla" && engine != "spongeforge" && engine != "arclight" && engine != "fabric" && engine != "spigot" && engine != "purpur" && engine != "forge" && engine != "neoforge" && engine != "quilt" {
				return finishFailure("SOFTWARE_ENGINE_UNSUPPORTED")
			}
			if engine == "vanilla" && plan.Artifact != nil || engine != "vanilla" && (plan.Artifact == nil || plan.Artifact.Engine != engine || plan.Artifact.Validate() != nil) {
				return finishFailure("SOFTWARE_ARTIFACT_INVALID")
			}
			payload.Project.SoftwareArtifact = plan.Artifact
			artifact := minecraftArtifact(payload.Project)
			software.Report(ctx, "DOWNLOAD", 40)
			result, e := helper("software.stage", workspacefs.Request{StageID: journal.PlanID, SoftwareArtifact: plan.Artifact, MinecraftArtifact: &artifact})
			if e != nil || !result.OK {
				return finishFailure("SOFTWARE_DOWNLOAD_FAILED")
			}
			mutated = true
			if exists {
				if _, e = m.command(ctx, "container", "rm", containerName(state.ServiceID)); e != nil {
					return finishFailure("SOFTWARE_RUNTIME_FAILED")
				}
			}
			target := ""
			if action == "RESET" {
				target = "RESET"
			}
			software.Report(ctx, "INSTALL", 60)
			result, e = helper("software.publish", workspacefs.Request{StageID: journal.PlanID, Args: workspacefs.Args{Target: target}})
			if e != nil || !result.OK {
				code := "SOFTWARE_PUBLISH_FAILED"
				switch result.Error {
				case "SOFTWARE_STAGE_MISSING", "SOFTWARE_STAGE_INVALID", "SOFTWARE_PUBLISH_PERMISSION_DENIED", "INVALID_SERVICE_PATH":
					code = result.Error
				}
				return finishFailure(code)
			}
		} else {
			mutated = true
			software.Report(ctx, "INSTALL", 60)
			if exists {
				if _, e = m.command(ctx, "container", "rm", containerName(state.ServiceID)); e != nil {
					return finishFailure("SOFTWARE_RUNTIME_FAILED")
				}
			}
			if action == "RESET" {
				result, e := helper("software.reset", workspacefs.Request{})
				if e != nil || !result.OK {
					return finishFailure("SOFTWARE_RESET_FAILED")
				}
				if payload.Project.Kind == "" {
					for index, args := range [][]string{{"init", "/app/project"}, {"-C", "/app/project", "remote", "add", "origin", payload.Project.RepositoryURL}, {"-C", "/app/project", "-c", "protocol.file.allow=never", "-c", "protocol.ext.allow=never", "fetch", "--depth=1", "--no-tags", "origin", payload.Project.Commit}, {"-C", "/app/project", "checkout", "--detach", "FETCH_HEAD"}} {
						if _, e = m.helper(ctx, payload, "git"+strconv.Itoa(index), m.gitImage, "git", args...); e != nil {
							return finishFailure("SOFTWARE_SOURCE_FAILED")
						}
					}
				}
			}
			if payload.Project.Kind == "steam" {
				if e = m.installSteam(ctx, payload); e != nil {
					return finishFailure("SOFTWARE_INSTALL_FAILED")
				}
			} else if payload.Project.Kind == "files" && action == "RESET" {
				next.Prepared = false
				next.RuntimeEdited = true
			} else {
				if _, e = m.helper(ctx, payload, "dependencies", payload.Runtime.Image, "/bin/sh", "-c", dependencyInstallScript(payload.Catalog.Install), "installer"); e != nil {
					return finishFailure("SOFTWARE_DEPENDENCIES_FAILED")
				}
			}
		}
	}
	if action != "ADOPT" {
		if e = m.createRuntime(ctx, payload, selected, next.Fingerprint); e != nil {
			return finishFailure("SOFTWARE_RUNTIME_FAILED")
		}
	}
	next.Ready = true
	// Keep the recovery gate until the journal and final state are both persisted.
	pending := next
	pending.SoftwarePending = journal.PlanID
	if e = m.setState(pending); e != nil {
		return finishFailure("SOFTWARE_JOURNAL_FAILED")
	}
	software.Report(ctx, "VERIFY", 80)
	if e = m.checkDisk(ctx, state.ServiceID); e != nil {
		if e.Error() == "SERVICE_DISK_LIMIT_EXCEEDED" {
			return finishFailure("SOFTWARE_DISK_LIMIT")
		}
		return finishFailure("SOFTWARE_DISK_MEASUREMENT_FAILED")
	}
	if payload.Project.Kind == "minecraft" {
		result, err := helper("runtime.preflight", workspacefs.Request{StartupMode: "java-jar", Entrypoint: "server.jar", PackageManager: "none"})
		if err != nil || !result.OK {
			return finishFailure("MINECRAFT_PREFLIGHT_FAILED")
		}
		if blockers, ok := result.Data["startBlockers"].([]any); !ok || len(blockers) > 0 {
			return finishFailure("MINECRAFT_PREFLIGHT_FAILED")
		}
	}
	m.mu.Lock()
	measured := m.states[state.ServiceID]
	m.mu.Unlock()
	next.UsedDiskBytes = measured.UsedDiskBytes
	next.DiskExceeded = measured.DiskExceeded
	if plan.Input.StartAfter {
		software.Report(ctx, "STARTING", 90)
		if e = m.observeStartWithSoftware(ctx, state.ServiceID, journal.PlanID); e != nil {
			return finishFailure("SOFTWARE_START_FAILED")
		}
	}
	journal.Status = "COMPLETED"
	journal.After = &next
	journal.Result = protocol.WorkspaceResult{OK: true, Data: map[string]any{"planId": journal.PlanID, "backupId": journal.BackupID, "engine": plan.Input.Target.Engine, "started": plan.Input.StartAfter}}
	if e = m.saveSoftware(journal); e != nil {
		return finishFailure("SOFTWARE_JOURNAL_FAILED")
	}
	if e = m.setState(next); e != nil {
		return journal.Result, nil
	}
	return journal.Result, nil
}
