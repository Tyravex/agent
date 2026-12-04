package serviceops

import (
	"context"
	"testing"
	"time"
)

type fakeStore struct{ r Record }

func (s *fakeStore) Load(string) (Record, error)   { return s.r, nil }
func (s *fakeStore) Save(_ string, r Record) error { s.r = r; return nil }

type fakeRuntime struct {
	o     Observation
	calls int
	out   Outcome
}

func (r *fakeRuntime) Observe(context.Context, string) (Observation, error) { return r.o, nil }
func (r *fakeRuntime) Start(context.Context, string) Outcome                { r.calls++; return r.out }
func setup() (*Controller, *fakeStore, *fakeRuntime, *time.Time) {
	s := &fakeStore{}
	r := &fakeRuntime{o: Observation{Exists: true, ExitCode: 137, OOMKilled: true, FinishedAt: "exit1"}, out: Failed}
	c := New(s, r)
	now := time.Unix(1000, 0)
	c.now = func() time.Time { return now }
	_ = c.Apply(Policy{ServiceID: "svc", Enabled: true, DesiredState: "RUNNING", MaxAttempts: 2, InitialDelaySeconds: 5, MaxDelaySeconds: 30, ResetAfterSeconds: 60, Version: 1})
	return c, s, r, &now
}
func TestBoundedRestartBackoff(t *testing.T) {
	c, s, r, now := setup()
	ctx := context.Background()
	_ = c.Tick(ctx, "svc")
	*now = now.Add(4 * time.Second)
	_ = c.Tick(ctx, "svc")
	if r.calls != 0 {
		t.Fatal("early retry")
	}
	*now = now.Add(time.Second)
	_ = c.Tick(ctx, "svc")
	_ = c.Tick(ctx, "svc")
	*now = now.Add(9 * time.Second)
	_ = c.Tick(ctx, "svc")
	if r.calls != 1 {
		t.Fatal("backoff")
	}
	*now = now.Add(time.Second)
	_ = c.Tick(ctx, "svc")
	_ = c.Tick(ctx, "svc")
	if r.calls != 2 || !s.r.Exhausted {
		t.Fatal("retry limit")
	}
	if s.r.Events[0].Kind != "OOM_KILLED" {
		t.Fatal("OOM diagnostic")
	}
}
func TestManualStopDisablesRecovery(t *testing.T) {
	c, s, r, now := setup()
	_ = c.Tick(context.Background(), "svc")
	_ = c.SetDesired("svc", "STOPPED")
	*now = now.Add(time.Hour)
	_ = c.Tick(context.Background(), "svc")
	if r.calls != 0 || !s.r.NextAttempt.IsZero() {
		t.Fatal("manual stop restarted")
	}
}
func TestRecoveryAndOwnershipGates(t *testing.T) {
	for _, gate := range []string{"RECOVERY_REQUIRED", "INSTALLATION_ACTIVE", "SOFTWARE_ACTIVE", "OWNERSHIP_UNAVAILABLE", "DISK_LIMIT"} {
		t.Run(gate, func(t *testing.T) {
			c, s, r, now := setup()
			r.o.BlockCode = gate
			_ = c.Tick(context.Background(), "svc")
			*now = now.Add(time.Hour)
			_ = c.Tick(context.Background(), "svc")
			if r.calls != 0 || s.r.Attempts != 0 {
				t.Fatal("blocked execution")
			}
		})
	}
}
func TestInterruptedAttemptNeverReplayed(t *testing.T) {
	c, s, r, _ := setup()
	s.r.Pending = true
	_ = c.Tick(context.Background(), "svc")
	if !s.r.Uncertain || r.calls != 0 {
		t.Fatal("unsafe retry")
	}
}
func TestStableRunResetsBudget(t *testing.T) {
	c, s, r, now := setup()
	s.r.Attempts = 2
	r.o.Running = true
	_ = c.Tick(context.Background(), "svc")
	*now = now.Add(time.Minute)
	_ = c.Tick(context.Background(), "svc")
	if s.r.Attempts != 0 {
		t.Fatal("stable window")
	}
}
func TestPolicyVersionAndOutboxAck(t *testing.T) {
	c, s, _, _ := setup()
	_ = c.SetDesired("svc", "STOPPED")
	p := s.r.Policy
	p.DesiredState = "RUNNING"
	_ = c.Apply(p)
	if s.r.Policy.DesiredState != "STOPPED" {
		t.Fatal("stale policy overwrote manual stop")
	}
	_ = c.Tick(context.Background(), "svc")
	events, _ := c.Outbox("svc")
	if len(events) != 1 {
		t.Fatal("missing stop event")
	}
	_ = c.Acknowledge("svc", []string{events[0].ID})
	events, _ = c.Outbox("svc")
	if len(events) != 0 {
		t.Fatal("ack")
	}
}
func TestFileStoreRoundTrip(t *testing.T) {
	s, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := New(s, &fakeRuntime{})
	p := Policy{ServiceID: "svc", Enabled: false, DesiredState: "STOPPED", MaxAttempts: 2, InitialDelaySeconds: 5, MaxDelaySeconds: 30, ResetAfterSeconds: 60}
	if err = c.Apply(p); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Load("../outside"); err == nil {
		t.Fatal("traversal")
	}
	r, err := s.Load("svc")
	if err != nil || r.Policy.ServiceID != "svc" {
		t.Fatal("persistence")
	}
}
func TestUnconfiguredDiagnosticsDoNotInventHistoricCrashes(t *testing.T) {
	c, s, r, _ := setup()
	s.r.Policy.Enabled = false
	s.r.Policy.Version = 0
	s.r.Policy.DesiredState = "STOPPED"
	s.r.IntentKnown = false
	if err := c.Tick(context.Background(), "svc"); err != nil {
		t.Fatal(err)
	}
	if len(s.r.Events) != 0 {
		t.Fatal("invented historic crash")
	}
	r.o.Running = true
	_ = c.Tick(context.Background(), "svc")
	_ = c.SetDesired("svc", "STOPPED")
	r.o.Running = false
	r.o.FinishedAt = "exit2"
	r.o.OOMKilled = false
	r.o.ExitCode = 0
	_ = c.Tick(context.Background(), "svc")
	if last := s.r.Events[len(s.r.Events)-1]; last.Kind != "STOPPED" || !last.Manual {
		t.Fatal("manual stop mislabeled")
	}
}
