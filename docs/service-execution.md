# Service execution v2

The opt-in executor supports outbound-only Node.js/npm and Python/pip services from public GitHub repositories. Both Linux Docker Engine and Windows Docker Desktop must run **Linux containers**. Java game server installation, inbound port allocation and application-level health verification are outside this contract.

## Activation

Deploy the Panel service project migration first. Configure the Panel encryption key and HTTPS endpoint, then set `SERVICE_AGENT_COMMANDS_ENABLED=true` in the backend environment and restart the backend through the normal deployment procedure. The Agent requires `docker.enabled: true`, `services.enabled: true` and an absolute, persistent `services.state_directory` (for example `/var/lib/tyravex/services` on Linux or `C:/ProgramData/Tyravex/services` on Windows). The directory must be writable only by the Agent account. Never commit real tokens or configuration files.

The executor uses the platform-local Docker socket or named pipe. Remote Docker endpoints are rejected. A Panel connection over HTTPS/WSS is required for ownership snapshots and encrypted environment delivery. When using a reverse proxy, configure the Panel trusted proxy IP allowlist; do not disable TLS checks.

Capabilities are advertised only when the executor is configured: `service.install.v2`, `service.lifecycle.v1`, `service.environment.secure.v1`, `service.disk-monitor.v1`.

## Installation

The Panel resolves a public Git reference to an immutable commit before queueing. The Agent verifies the fetched commit, installs dependencies into a dedicated persistent Docker volume as UID 1000, and starts the selected fixed startup mode. It publishes no ports. Secrets are fetched over the authenticated session-bound HTTPS endpoint, staged in a temporary environment file, and removed after Docker container creation. They are excluded from command arguments, job snapshots and local state records. The Docker daemon and authorized host administrators can inspect a container environment.

Containers use read-only root filesystems, a bounded temporary filesystem, memory/CPU/PID limits, dropped capabilities and bounded Docker logs. Dependency installation intentionally executes the selected project's package lifecycle scripts inside the service container; approve source code before installation.

Completion confirms the process remains running during the initial startup observation; it does not confirm Discord login, Telegram connectivity or MongoDB availability. Container logs must be inspected locally for application-specific failures and may contain application secrets.

## Monitored storage

Every five seconds the Agent measures the persistent volume. Exceeding its configured limit cancels installation and stops the owned runtime container. Measurement failure also stops the runtime container. This is a monitored-stop policy, not a hard filesystem quota: writes may temporarily exceed the limit. Image layers and Docker log files are not charged to the service volume. Start/restart checks volume usage before execution. No service data is automatically deleted.

## Recovery

Only containers with the correct managed/service/node labels are controlled. Existing unknown containers and partially installed volumes are preserved and installation refuses to overwrite them. Persistent state must survive Agent restarts. A changed node token does not affect normal start/stop, but changes installation fingerprints.

The Panel persists command IDs before sending. A command with uncertain outcome becomes UNKNOWN and is not resent. The job remains active with `AGENT_OUTCOME_UNKNOWN`; verify the actual container and data before an operator reconciles the job. There is no destructive automatic reinstall or cleanup.

## Review builds before activation

The PowerShell build script accepts `-TargetOS windows|linux`, `-Architecture amd64|arm64` and `-OutputDirectory`. For isolated local review builds from the repository root:

```powershell
./scripts/build.ps1 -TargetOS windows -OutputDirectory bin/review-services-v2/windows-amd64
./scripts/build.ps1 -TargetOS linux -OutputDirectory bin/review-services-v2/linux-amd64
```

The script only compiles; it does not launch the Agent or containers. Dirty source trees are identified by a `-dirty` commit suffix in binary version metadata. Output is ignored by Git. The default build output remains `bin/tyravex-agent.exe` for Windows; use separate output directories when preserving a currently deployed binary.

## Explicit private CA trust

For a local/private HTTPS endpoint, set `panel.ca_file` to the PEM CA certificate that signed the Panel certificate. The service executor adds this CA to the normal certificate pool; certificate chains and hostnames remain verified. Invalid or missing CA files prevent service execution startup. Do not disable TLS verification.

For a localhost-only test, `go run ./cmd/tyravex-local-cert --out <directory>` generates a 90-day CA certificate, server certificate and private server key without changing system trust or overwriting existing certificate files. Configure the server certificate/key on the Panel HTTPS listener and the public CA certificate on the Agent. Generated secrets and runtime state must remain outside version control. The local test deployment uses HTTPS on 127.0.0.1:8443 and the separate authenticated Agent API on 127.0.0.1:8080. A remote Linux deployment requires a valid certificate for its actual Panel hostname.

## Application profiles and pnpm

The Panel resolves application presets into the same installation descriptor, without sending catalog metadata or installer shell code. Profiles using Node.js/pnpm require `service.package-manager.pnpm.v1`, advertised only with execution enabled. Dependency recipes are separated in `internal/installation/dependency_installer.go`.

The fixed pnpm recipe pins 10.10.0 through Corepack, disables project-driven manager selection, requires the frozen lockfile, uses a store under the monitored service volume and runs the project build script when present. Runtime starts the resolved Node entrypoint; package-manager selection cannot change the host runtime or mount paths.

Dynamica requires a prepared PostgreSQL database and a bot token supplied through the Panel. No database provisioning/migration is performed. Projects needing Rust/Go/Java/native binaries, interactive setup, configuration file templates, additional system libraries or published ports are not made executable by this pnpm extension. Catalog entries for those projects remain previews until an appropriate installer exists.
