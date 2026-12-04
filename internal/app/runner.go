package app

import (
	"context"
	"log"
	"strings"
	"time"

	commands "github.com/Tyravex/agent/internal/command"
	"github.com/Tyravex/agent/internal/config"
	transport "github.com/Tyravex/agent/internal/transport/panelws"
)

const (
	reconnectInitialDelay = 2 * time.Second
	reconnectMaxDelay     = 30 * time.Second
)

type Runner struct {
	config                 config.Config
	transport              *transport.Client
	ownershipConnections   *commands.OwnershipConnectionManager
	ownership              *transport.OwnershipExecution
	localDockerHost        string
	localOwnershipIdentity *ownershipIdentity
	startedAt              time.Time
	additionalServices     *additionalServiceState
}

func NewRunner(cfg config.Config) *Runner {
	syncManager := commands.NewOwnershipSyncManager(cfg.NodeID)

	return &Runner{
		config:               cfg,
		transport:            transport.NewClient(cfg),
		ownershipConnections: commands.NewOwnershipConnectionManager(syncManager),
		startedAt:            time.Now(),
	}
}

func (r *Runner) OwnershipState() string {
	return string(r.ownershipConnections.Status().State)
}

func (r *Runner) Run(ctx context.Context) {
	log.Printf("Tyravex Agent started, node: %s", r.config.NodeID)
	defer log.Println("Tyravex Agent stopped")

	if r.config.ServicesEnabled {
		manager, err := r.prepareServices()
		if err != nil {
			log.Print("Service execution initialization failed; agent stopped")
			return
		}
		monitorCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		go manager.RunMonitor(monitorCtx)
		go manager.RunMetricsSampler(monitorCtx)
		r.runAdditionalServices(monitorCtx)
	}
	reconnectDelay := reconnectInitialDelay

	for ctx.Err() == nil {
		session, err := r.connectServices(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("Panel WebSocket connection failed: %v", err)
		} else {
			welcome := session.Welcome()

			log.Printf(
				"Panel WebSocket connected, heartbeat interval: %ds",
				welcome.HeartbeatIntervalSeconds,
			)

			connectedAt := time.Now()

			r.runSession(ctx, session)
			session.Close()

			if time.Since(connectedAt) >= 30*time.Second {
				reconnectDelay = reconnectInitialDelay
			}

			if ctx.Err() != nil {
				return
			}

			log.Printf(
				"Panel WebSocket disconnected: %v",
				session.Err(),
			)
		}

		if !waitForReconnect(ctx, reconnectDelay) {
			return
		}

		reconnectDelay *= 2
		if reconnectDelay > reconnectMaxDelay {
			reconnectDelay = reconnectMaxDelay
		}
	}
}

func (r *Runner) runSession(
	ctx context.Context,
	session *transport.Session,
) {
	interval := time.Duration(
		session.Welcome().HeartbeatIntervalSeconds,
	) * time.Second

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	if !r.sendHeartbeat(ctx, session) {
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-session.Done():
			return
		case <-ticker.C:
			if !r.sendHeartbeat(ctx, session) {
				return
			}
		}
	}
}

func (r *Runner) sendHeartbeat(
	ctx context.Context,
	session *transport.Session,
) bool {
	if ctx.Err() != nil {
		return false
	}

	uptime := int64(time.Since(r.startedAt) / time.Second)
	if uptime < 0 {
		uptime = 0
	}

	heartbeat := transport.Heartbeat{
		UptimeSeconds: uptime,
		Docker:        r.dockerStatus(ctx),
	}

	if ctx.Err() != nil {
		return false
	}

	if err := session.SendHeartbeat(ctx, heartbeat); err != nil {
		if ctx.Err() == nil {
			log.Printf("WebSocket heartbeat failed: %v", err)
		}
		return false
	}

	log.Println("WebSocket heartbeat OK")
	return true
}

func (r *Runner) dockerStatus(
	ctx context.Context,
) transport.DockerStatus {
	unavailable := transport.DockerStatus{
		Available: false,
		Version:   nil,
	}

	if !r.config.DockerEnabled || ctx.Err() != nil {
		return unavailable
	}

	client, err := r.newDockerStatusClient()
	if err != nil {
		log.Printf("Docker client initialization failed: %v", err)
		return unavailable
	}
	defer client.Close()

	info, err := client.Inspect(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("Docker inspection failed: %v", err)
		}
		return unavailable
	}

	version := strings.TrimSpace(info.ServerVersion)
	if version == "" || len(version) > 128 {
		return unavailable
	}

	return transport.DockerStatus{
		Available: true,
		Version:   &version,
	}
}

func waitForReconnect(
	ctx context.Context,
	delay time.Duration,
) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}
