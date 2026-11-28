package installation

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Tyravex/agent/internal/transport/protocol"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func metricsFixture(t *testing.T, running bool, stats string, statsError bool) (*Manager, *[][]string) {
	t.Helper()
	calls := [][]string{}
	manager, err := NewManager("node-1", "fixture-token", t.TempDir(), func(ctx context.Context, args ...string) (string, error) {
		calls = append(calls, append([]string(nil), args...))
		line := strings.Join(args, " ")
		if strings.Contains(line, "{{json .Config.Labels}}") {
			return `{"dev.tyravex.managed":"true","dev.tyravex.node":"node-1","dev.tyravex.service":"service-1"}`, nil
		}
		if strings.Contains(line, "{{.State.Running}}") {
			if running {
				return "true", nil
			}
			return "false", nil
		}
		if strings.Contains(line, "{{json .HostConfig.PortBindings}}") {
			return `{}`, nil
		}
		if strings.HasPrefix(line, "container stats ") {
			if statsError {
				return "", errors.New("fixture-failure")
			}
			return stats, nil
		}
		t.Errorf("unexpected Docker operation: %s", line)
		return "", errors.New("unexpected Docker operation")
	})
	if err != nil {
		t.Fatal(err)
	}
	payload := testPayload(t)
	disk := int64(128)
	manager.states["service-1"] = State{ServiceID: "service-1", NodeID: "node-1", Ready: true, Prepared: true, Configuration: &payload, UsedDiskBytes: &disk}
	manager.ConfigureWorkspaceRunner(func(context.Context, ...string) (string, error) {
		t.Error("metrics invoked a helper or logs")
		return "", errors.New("unexpected helper")
	})
	return manager, &calls
}

func metricsRequest() protocol.WorkspaceRequest {
	return protocol.WorkspaceRequest{NodeID: "node-1", ServiceID: "service-1", RequestID: "12345678-1234-1234-1234-123456789abc", Operation: "runtime.metrics"}
}

func TestRuntimeMetricsSkipsPreflightLogsAndDiskScan(t *testing.T) {
	manager, calls := metricsFixture(t, true, `{"CPUPerc":"2.5%","MemUsage":"2MiB / 512MiB"}`, false)
	manager.metricSamples = map[string]metricSample{"service-1": {measuredAt: time.Now(), cpu: 2.5, memory: int64(2 * 1048576)}}
	before := manager.states["service-1"]
	manager.active["service-1"] = func() {}
	result, err := manager.Workspace(context.Background(), metricsRequest())
	if err != nil || !result.OK {
		t.Fatal("metrics read failed", err)
	}
	if result.Data["running"] != true || result.Data["cpuPercent"] != 2.5 || result.Data["memoryBytes"] != int64(2*1048576) {
		t.Fatal("unexpected readings", result.Data)
	}
	if len(*calls) != 3 {
		t.Fatalf("expected only ownership, running and published ports, got %d operations", len(*calls))
	}
	if !reflect.DeepEqual(before, manager.states["service-1"]) {
		t.Fatal("read changed managed service state")
	}
	encoded, err := json.Marshal(result)
	if err != nil || strings.Contains(string(encoded), "logs") || strings.Contains(string(encoded), "startBlockers") || strings.Contains(string(encoded), "fixture-token") {
		t.Fatal("invalid or private telemetry payload")
	}
}

func TestRuntimeMetricsStoppedAndUnknownUsage(t *testing.T) {
	manager, calls := metricsFixture(t, false, "", false)
	result, err := manager.Workspace(context.Background(), metricsRequest())
	if err != nil || result.Data["running"] != false || result.Data["memoryBytes"] != 0 || result.Data["cpuPercent"] != 0 || len(*calls) != 3 {
		t.Fatal("stopped process was not represented correctly")
	}
	manager, _ = metricsFixture(t, true, "", true)
	result, err = manager.Workspace(context.Background(), metricsRequest())
	if err != nil || result.Data["running"] != true || result.Data["memoryBytes"] != nil || result.Data["cpuPercent"] != nil {
		t.Fatal("unknown resource usage was replaced by zero")
	}
}

func TestRuntimeMetricsEnforcesOwnershipAndBinding(t *testing.T) {
	manager, calls := metricsFixture(t, true, "", false)
	request := metricsRequest()
	request.NodeID = "foreign-node"
	if _, err := manager.Workspace(context.Background(), request); err == nil || len(*calls) != 0 {
		t.Fatal("foreign binding reached Docker")
	}
	manager.run = func(context.Context, ...string) (string, error) {
		return `{"dev.tyravex.managed":"true","dev.tyravex.node":"foreign-node","dev.tyravex.service":"service-1"}`, nil
	}
	if _, err := manager.Workspace(context.Background(), metricsRequest()); err == nil {
		t.Fatal("foreign container ownership accepted")
	}
}

func TestRuntimeStatusStillIncludesPreflightAndLogs(t *testing.T) {
	manager, _ := metricsFixture(t, false, "", false)
	manager.workspaceBinary = filepath.Join(t.TempDir(), "fixture-helper")
	if err := os.WriteFile(manager.workspaceBinary, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	manager.ConfigureWorkspaceRunner(func(_ context.Context, args ...string) (string, error) {
		if len(args) >= 2 && args[1] == "logs" {
			return "fixture-status-log", nil
		}
		return `{"ok":true,"data":{"startBlockers":["PROJECT_FILES_MISSING"]}}`, nil
	})
	request := metricsRequest()
	request.Operation = "runtime.status"
	result, err := manager.Workspace(context.Background(), request)
	if err != nil || !result.OK || result.Data["logs"] != "fixture-status-log" || result.Data["startBlockers"] == nil {
		t.Fatal("full status lost console fields", err)
	}
}

func TestRuntimeMetricsRejectsInvalidNumericUsage(t *testing.T) {
	manager, _ := metricsFixture(t, true, `{"CPUPerc":"NaN%","MemUsage":"+InfMiB / 512MiB"}`, false)
	result, err := manager.Workspace(context.Background(), metricsRequest())
	if err != nil || result.Data["cpuPercent"] != nil || result.Data["memoryBytes"] != nil {
		t.Fatal("invalid numeric usage accepted")
	}
	if _, err := json.Marshal(result); err != nil {
		t.Fatal("metrics could not be encoded")
	}
	for _, input := range []string{"-1MiB", "NaNMiB", "9999999999999999999999GiB", "unknown"} {
		if parseMemoryBytes(input) != nil {
			t.Fatalf("accepted invalid usage %q", input)
		}
	}
}
