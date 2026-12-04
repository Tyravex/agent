// Package serviceops coordinates bounded recovery independently of Docker restart policies.
package serviceops

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

type Policy struct {
	ServiceID           string `json:"serviceId"`
	Enabled             bool   `json:"enabled"`
	DesiredState        string `json:"desiredState"`
	MaxAttempts         int    `json:"maxAttempts"`
	InitialDelaySeconds int    `json:"initialDelaySeconds"`
	MaxDelaySeconds     int    `json:"maxDelaySeconds"`
	ResetAfterSeconds   int    `json:"resetAfterSeconds"`
	Version             int    `json:"version"`
}
type Event struct {
	ID         string    `json:"id"`
	ServiceID  string    `json:"serviceId"`
	Kind       string    `json:"kind"`
	OccurredAt time.Time `json:"occurredAt"`
	ExitCode   *int      `json:"exitCode"`
	OOMKilled  bool      `json:"oomKilled"`
	Manual     bool      `json:"manual"`
	Attempt    int       `json:"attempt"`
	Code       *string   `json:"code"`
}
type Observation struct {
	Running    bool
	Exists     bool
	ExitCode   int
	OOMKilled  bool
	FinishedAt string
	// BlockCode includes installation, software/recovery, disk and ownership gates.
	BlockCode string
}
type Outcome string

const (
	Started Outcome = "started"
	Failed  Outcome = "failed"
	Unknown Outcome = "unknown"
)

type Runtime interface {
	Observe(context.Context, string) (Observation, error)
	Start(context.Context, string) Outcome
}
type Record struct {
	Policy       Policy    `json:"policy"`
	IntentKnown  bool      `json:"intentKnown"`
	Attempts     int       `json:"attempts"`
	NextAttempt  time.Time `json:"nextAttempt"`
	RunningSince time.Time `json:"runningSince"`
	LastExit     string    `json:"lastExit"`
	WasRunning   bool      `json:"wasRunning"`
	Pending      bool      `json:"pending"`
	Uncertain    bool      `json:"uncertain"`
	Exhausted    bool      `json:"exhausted"`
	LastBlock    string    `json:"lastBlock"`
	Events       []Event   `json:"events"`
}
type Store interface {
	Load(string) (Record, error)
	Save(string, Record) error
}
type Controller struct {
	mu      sync.Mutex
	store   Store
	runtime Runtime
	now     func() time.Time
}

func New(store Store, runtime Runtime) *Controller {
	return &Controller{store: store, runtime: runtime, now: time.Now}
}
func valid(p Policy) bool {
	return safeID.MatchString(p.ServiceID) && (p.DesiredState == "RUNNING" || p.DesiredState == "STOPPED") && p.MaxAttempts >= 1 && p.MaxAttempts <= 10 && p.InitialDelaySeconds >= 5 && p.InitialDelaySeconds <= 300 && p.MaxDelaySeconds >= p.InitialDelaySeconds && p.MaxDelaySeconds <= 3600 && p.ResetAfterSeconds >= 60 && p.ResetAfterSeconds <= 86400 && p.Version >= 0
}
func (c *Controller) Apply(p Policy) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !valid(p) {
		return errors.New("invalid restart policy")
	}
	r, err := c.store.Load(p.ServiceID)
	if err != nil {
		return err
	}
	if r.Policy.ServiceID != "" && p.Version <= r.Policy.Version {
		return nil
	}
	r.Policy = p
	if p.Version > 0 {
		r.IntentKnown = true
	}
	if p.DesiredState == "STOPPED" {
		r.NextAttempt = time.Time{}
		r.Attempts = 0
		r.Exhausted = false
	}
	return c.store.Save(p.ServiceID, r)
}

// SetDesired must run before manual START/STOP/KILL, even if dispatch later fails.
func (c *Controller) SetDesired(id, state string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, err := c.store.Load(id)
	if err != nil {
		return err
	}
	if r.Policy.ServiceID == "" {
		return errors.New("restart policy not synchronized")
	}
	if state != "RUNNING" && state != "STOPPED" {
		return errors.New("invalid desired state")
	}
	r.Policy.DesiredState = state
	r.IntentKnown = true
	r.NextAttempt = time.Time{}
	r.Attempts = 0
	r.Exhausted = false
	r.Uncertain = false
	r.Pending = false
	return c.store.Save(id, r)
}
func (c *Controller) SetDesiredIfConfigured(id, state string) error {
	c.mu.Lock()
	r, err := c.store.Load(id)
	configured := r.Policy.ServiceID != ""
	c.mu.Unlock()
	if err != nil {
		return err
	}
	if !configured {
		return nil
	}
	return c.SetDesired(id, state)
}
func (c *Controller) append(r *Record, kind string, o Observation, code string, manual bool) error {
	if len(r.Events) >= 1000 {
		return errors.New("runtime event outbox full")
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return err
	}
	var reason *string
	if code != "" {
		reason = &code
	}
	var exit *int
	if o.Exists && !o.Running {
		v := o.ExitCode
		exit = &v
	}
	r.Events = append(r.Events, Event{ID: hex.EncodeToString(id), ServiceID: r.Policy.ServiceID, Kind: kind, OccurredAt: c.now().UTC(), ExitCode: exit, OOMKilled: o.OOMKilled, Manual: manual, Attempt: r.Attempts, Code: reason})
	return nil
}
func (c *Controller) Tick(ctx context.Context, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, err := c.store.Load(id)
	if err != nil {
		return err
	}
	if r.Policy.ServiceID == "" {
		return nil
	}
	now := c.now()
	o, err := c.runtime.Observe(ctx, id)
	if err != nil {
		return err
	}
	if r.Pending {
		r.Pending = false
		r.Uncertain = true
		if err = c.append(&r, "RESTART_BLOCKED", o, "OUTCOME_UNKNOWN", false); err != nil {
			return err
		}
	}
	if o.Running {
		if !r.WasRunning {
			r.RunningSince = now
			if err = c.append(&r, "STARTED", o, "", false); err != nil {
				return err
			}
		}
		r.WasRunning = true
		r.Uncertain = false
		r.NextAttempt = time.Time{}
		if !r.RunningSince.IsZero() && now.Sub(r.RunningSince) >= time.Duration(r.Policy.ResetAfterSeconds)*time.Second {
			r.Attempts = 0
			r.Exhausted = false
		}
		return c.store.Save(id, r)
	}
	exitID := o.FinishedAt
	if o.Exists && exitID != "" && exitID != r.LastExit {
		if !r.IntentKnown && !r.WasRunning && r.LastExit == "" {
			r.LastExit = exitID
			return c.store.Save(id, r)
		}
		r.LastExit = exitID
		manual := r.Policy.DesiredState == "STOPPED" && r.IntentKnown
		kind := "CRASHED"
		code := ""
		if o.ExitCode != 0 {
			code = "EXIT_NONZERO"
		}
		if o.OOMKilled {
			kind = "OOM_KILLED"
			code = "OOM"
		}
		if manual {
			kind = "STOPPED"
			code = "USER_STOP"
		}
		if err = c.append(&r, kind, o, code, manual); err != nil {
			return err
		}
	}
	r.WasRunning = false
	r.RunningSince = time.Time{}
	if !r.Policy.Enabled || r.Policy.DesiredState != "RUNNING" || r.Uncertain {
		return c.store.Save(id, r)
	}
	if o.BlockCode != "" {
		if o.BlockCode != r.LastBlock {
			if err = c.append(&r, "RESTART_BLOCKED", o, o.BlockCode, false); err != nil {
				return err
			}
			r.LastBlock = o.BlockCode
		}
		return c.store.Save(id, r)
	}
	r.LastBlock = ""
	if r.Attempts >= r.Policy.MaxAttempts {
		if !r.Exhausted {
			if err = c.append(&r, "RESTART_EXHAUSTED", o, "RETRY_LIMIT", false); err != nil {
				return err
			}
			r.Exhausted = true
		}
		return c.store.Save(id, r)
	}
	if r.NextAttempt.IsZero() {
		delay := time.Duration(r.Policy.InitialDelaySeconds) * time.Second * time.Duration(1<<r.Attempts)
		maximum := time.Duration(r.Policy.MaxDelaySeconds) * time.Second
		if delay > maximum {
			delay = maximum
		}
		r.NextAttempt = now.Add(delay)
		if err = c.append(&r, "RESTART_SCHEDULED", o, "", false); err != nil {
			return err
		}
		return c.store.Save(id, r)
	}
	if now.Before(r.NextAttempt) {
		return nil
	}
	// Persist uncertainty before dispatch. A process crash cannot replay this attempt.
	r.Attempts++
	r.Pending = true
	r.NextAttempt = time.Time{}
	if err = c.store.Save(id, r); err != nil {
		return err
	}
	outcome := c.runtime.Start(ctx, id)
	r.Pending = false
	if outcome == Unknown {
		r.Uncertain = true
		err = c.append(&r, "RESTART_BLOCKED", o, "OUTCOME_UNKNOWN", false)
	} else if outcome == Failed {
		err = c.append(&r, "START_FAILED", o, "START_FAILED", false)
	}
	if err != nil {
		return err
	}
	return c.store.Save(id, r)
}
func (c *Controller) Outbox(id string) ([]Event, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, err := c.store.Load(id)
	return append([]Event(nil), r.Events...), err
}
func (c *Controller) Acknowledge(id string, ids []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, err := c.store.Load(id)
	if err != nil {
		return err
	}
	ack := map[string]bool{}
	for _, id := range ids {
		ack[id] = true
	}
	retained := r.Events[:0]
	for _, e := range r.Events {
		if !ack[e.ID] {
			retained = append(retained, e)
		}
	}
	r.Events = retained
	return c.store.Save(id, r)
}
