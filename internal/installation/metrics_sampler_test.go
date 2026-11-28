package installation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSamplerBatchesRunningManagedServices(t *testing.T) {
	m, _ := metricsFixture(t, true, "", false)
	second := m.states["service-1"]
	second.ServiceID = "service-2"
	m.states[second.ServiceID] = second
	pending := second
	pending.ServiceID = "unfinished"
	pending.Ready = false
	m.states[pending.ServiceID] = pending
	statsCalls := 0
	m.run = func(_ context.Context, args ...string) (string, error) {
		line := strings.Join(args, " ")
		if strings.HasPrefix(line, "container ls ") {
			if !strings.Contains(line, "label=dev.tyravex.node=node-1") || !strings.Contains(line, "label=dev.tyravex.managed=true") {
				t.Fatal("sampler omitted node ownership filters")
			}
			return "{\"ID\":\"one\",\"Names\":\"tyravex-service-1\",\"State\":\"running\"}\n{\"ID\":\"two\",\"Names\":\"tyravex-service-2\",\"State\":\"running\"}\n{\"ID\":\"other\",\"Names\":\"tyravex-unfinished\",\"State\":\"running\"}", nil
		}
		if strings.HasPrefix(line, "container stats ") {
			statsCalls++
			if strings.Contains(line, "unfinished") || !strings.Contains(line, "tyravex-service-1") || !strings.Contains(line, "tyravex-service-2") {
				t.Fatal("invalid sample batch", line)
			}
			return "{\"Name\":\"tyravex-service-1\",\"CPUPerc\":\"2.5%\",\"MemUsage\":\"2MiB / 512MiB\"}\n{\"Name\":\"tyravex-service-2\",\"CPUPerc\":\"0.0%\",\"MemUsage\":\"1MiB / 512MiB\"}", nil
		}
		return "", errors.New("unexpected Docker command")
	}
	before := time.Now()
	m.collectMetrics(context.Background())
	if statsCalls != 1 || len(m.metricSamples) != 2 || m.metricSamples["service-1"].memory != int64(2097152) || m.metricSamples["service-2"].cpu != 0 || m.metricSamples["service-1"].measuredAt.Before(before) {
		t.Fatal("invalid batch or sample timestamp", m.metricSamples)
	}
}

func TestSamplerCannotRestoreAnInvalidatedInflightSample(t *testing.T) {
	m, _ := metricsFixture(t, true, "", false)
	m.run = func(_ context.Context, args ...string) (string, error) {
		if args[1] == "ls" {
			return `{"ID":"one","Names":"tyravex-service-1","State":"running"}`, nil
		}
		m.invalidateMetricSample("service-1")
		return `{"Name":"tyravex-service-1","CPUPerc":"1%","MemUsage":"1MiB / 512MiB"}`, nil
	}
	m.collectMetrics(context.Background())
	if len(m.metricSamples) != 0 {
		t.Fatal("old sample survived lifecycle invalidation")
	}
}

func TestExpiredSamplesAreUnknownAndStoppedContainersAreEvicted(t *testing.T) {
	m, _ := metricsFixture(t, true, "", false)
	m.metricSamples = map[string]metricSample{"service-1": {measuredAt: time.Now().Add(-time.Minute), cpu: 15, memory: int64(5)}}
	result, err := m.Workspace(context.Background(), metricsRequest())
	if err != nil || result.Data["metricsFresh"] != false || result.Data["cpuPercent"] != nil || result.Data["memoryBytes"] != nil {
		t.Fatal("stale reading displayed as fresh", err, result.Data)
	}
	m.run = func(_ context.Context, args ...string) (string, error) {
		if args[1] != "ls" {
			t.Fatal("stats sampled a stopped container")
		}
		return `{"ID":"one","Names":"tyravex-service-1","State":"exited"}`, nil
	}
	m.collectMetrics(context.Background())
	if len(m.metricSamples) != 0 {
		t.Fatal("stopped container sample retained")
	}
}

func TestIndependentRuntimeReadsNeverCollectResourceStats(t *testing.T) {
	for _, operation := range []string{"runtime.logs", "runtime.network", "runtime.preflight"} {
		t.Run(operation, func(t *testing.T) {
			m, _ := metricsFixture(t, true, "", false)
			m.ConfigureWorkspaceRunner(func(_ context.Context, args ...string) (string, error) {
				if len(args) > 1 && args[1] == "logs" {
					return "console-output", nil
				}
				t.Fatal("running read launched startup helper")
				return "", nil
			})
			request := metricsRequest()
			request.Operation = operation
			result, err := m.Workspace(context.Background(), request)
			if err != nil || !result.OK || result.Data["diagnostics"] == nil {
				t.Fatal("independent read failed", err)
			}
			if operation == "runtime.logs" && result.Data["logs"] != "console-output" {
				t.Fatal("console output missing")
			}
			if operation == "runtime.preflight" && result.Data["startBlockers"] == nil {
				t.Fatal("running preflight missing")
			}
		})
	}
}
