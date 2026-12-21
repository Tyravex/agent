package installation

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/serviceops"
	"strings"
)

type OperationsRuntime struct {
	Manager   *Manager
	Ownership func(string) bool
}

func (a *OperationsRuntime) Observe(ctx context.Context, id string) (serviceops.Observation, error) {
	m := a.Manager
	if m == nil || a.Ownership == nil || !a.Ownership(id) {
		return serviceops.Observation{BlockCode: "OWNERSHIP_UNAVAILABLE"}, nil
	}
	m.mu.Lock()
	s, known := m.states[id]
	_, active := m.active[id]
	m.mu.Unlock()
	o := serviceops.Observation{}
	if !known || !s.Ready || s.Configuration == nil || !s.Prepared {
		o.BlockCode = "INSTALLATION_ACTIVE"
	} else if s.TransferID != "" || s.SoftwarePending != "" || s.MinecraftPending != "" {
		o.BlockCode = "RECOVERY_REQUIRED"
	} else if active {
		o.BlockCode = "SOFTWARE_ACTIVE"
	} else if s.DiskExceeded {
		o.BlockCode = "DISK_LIMIT"
	}
	if !known {
		return o, nil
	}
	if err := m.ownedContainer(ctx, id); err != nil {
		return o, err
	}
	output, err := m.command(ctx, "container", "inspect", "--format", `{"running":{{.State.Running}},"exitCode":{{.State.ExitCode}},"oomKilled":{{.State.OOMKilled}},"finishedAt":{{json .State.FinishedAt}}}`, containerName(id))
	if err != nil {
		return o, err
	}
	var state struct {
		Running  bool   `json:"running"`
		ExitCode int    `json:"exitCode"`
		OOM      bool   `json:"oomKilled"`
		Finished string `json:"finishedAt"`
	}
	if json.Unmarshal([]byte(output), &state) != nil {
		return o, errors.New("runtime diagnostics unavailable")
	}
	o.Exists = true
	o.Running = state.Running
	o.ExitCode = state.ExitCode
	o.OOMKilled = state.OOM
	o.FinishedAt = state.Finished
	if strings.HasPrefix(o.FinishedAt, "0001-") {
		o.FinishedAt = ""
	}
	return o, nil
}
func (a *OperationsRuntime) Start(ctx context.Context, id string) serviceops.Outcome {
	if a.Manager == nil || a.Ownership == nil || !a.Ownership(id) {
		return serviceops.Failed
	}
	m := a.Manager
	m.mu.Lock()
	_, active := m.active[id]
	if active {
		m.mu.Unlock()
		return serviceops.Failed
	}
	ctx, cancel := context.WithCancel(ctx)
	m.active[id] = cancel
	m.mu.Unlock()
	defer func() { cancel(); m.mu.Lock(); delete(m.active, id); m.mu.Unlock() }()
	if err := m.Start(ctx, id); err != nil {
		snapshot, observeErr := a.Observe(ctx, id)
		if observeErr != nil {
			return serviceops.Unknown
		}
		if snapshot.Running {
			return serviceops.Started
		}
		return serviceops.Failed
	}
	return serviceops.Started
}

// ConfigureControlledRestarts is called only after an explicit policy has been synchronized.
func (a *OperationsRuntime) ConfigureControlledRestarts(ctx context.Context, id string) error {
	if a.Manager == nil || a.Ownership == nil || !a.Ownership(id) {
		return errors.New("ownership unavailable")
	}
	if err := a.Manager.ownedContainer(ctx, id); err != nil {
		return err
	}
	_, err := a.Manager.command(ctx, "container", "update", "--restart=no", containerName(id))
	return err
}
