# Managed Agent updates

The Panel updater does not update node Agents. Each node has an independent
`tyravex-agent-updater` supervisor. It owns exactly one Agent child process and a
protected release directory. It does not restart Docker or stop service containers.
Only one supervisor may hold the directory lock.

## First activation

1. Deploy the Panel migration `20261228010000_node_agent_updates` first.
2. Obtain the updater executable matching the **host** OS and CPU. Keep the existing
   Agent executable and Linux workspace/SFTP helpers together in an initial directory.
   Windows with Docker Desktop also needs matching Linux helpers.
3. Keep the existing `config.yml`, service state, SFTP host key, Restic binary and
   environment variables at their existing paths. The working directory stays the
   directory containing `config.yml`. The file must keep that name because existing
   Agent releases load it from their working directory. Use absolute paths for external resources.
4. Provision the trusted **public** Ed25519 key through your trusted deployment
   channel. Do not fetch a replacement key from the release being verified. The
   private key belongs only in the protected release signing secret. The reviewed
   public key is `deployment/agent-update-public.pub`; pin its fingerprint through
   your trusted deployment channel before first activation.
5. Stop the old Agent launcher/task/service, leaving service containers untouched.
   Start the updater instead. Never start both launchers concurrently.

Windows example (adjust existing absolute paths):

```powershell
& 'C:\Tyravex\tyravex-agent-updater.exe' -config 'C:\Tyravex\config.yml' -initial 'C:\Tyravex\initial' -state 'C:\ProgramData\Tyravex\agent-updates' -public-key 'C:\Tyravex\update-public.pem'
```

Linux example:

```sh
/opt/tyravex/tyravex-agent-updater -config /etc/tyravex/agent/config.yml -initial /opt/tyravex/agent-initial -state /var/lib/tyravex/agent-updates -public-key /etc/tyravex/agent/update-public.pem
```

Review `deployment/tyravex-agent-updater.service` for systemd autostart, or
`scripts/Register-AgentUpdater.ps1` for a Windows startup task. Registration is
explicit and does not start the task. Configure the service account's Docker
access. Restrict configuration, release root and private logs to that account and
administrators (Windows ACLs require explicit configuration; Unix mode bits alone
do not configure an NTFS ACL). Preserve the deployment's existing environment.

## Panel workflow

Open **Updates → Agents** in the administration sidebar and select a node.
The node's **Agent** tab links to the same update screen. The overview supports
name search and pages of 25 nodes; it shows observed versions, connection status,
worker readiness and pending updates. Panel updates remain a separate entry in
the same sidebar category. Channels are stable or testing (beta/RC).
Automatic checks run every six hours and share one bounded GitHub request across
nodes. Notifications target active users with node management permission and link
to the relevant node. A manual check is rate limited to one network attempt per
minute; repeated browser refreshes do not repeatedly contact GitHub.

Reading needs `node:read`; configuration/checking needs `node:manage`. Reviewing
and installing also needs `system:manage`. Installation requires the current account
password. Plans expire after ten minutes and bind the exact worker, platform and
previous version. A backend restart invalidates pending **preview tokens**, while
already requested operations remain in PostgreSQL.

The Agent reports its version in its existing WebSocket hello. The worker reports
host platform and liveness through authenticated outbound HTTPS requests. No new
public inbound port is opened. Its local health check uses the separate loopback
API token, and verifies node identity, version, platform and ownership readiness.

## Execution and recovery

The worker downloads the signed manifest and exact binary set, checks Ed25519,
byte lengths and SHA-256, then verifies the candidate executable's identity.
Only after verification does it stop its own Agent child and switch to the new
directory. It retains the previous directory and does not rewrite configuration,
tokens, worlds, service volumes or service databases.

Active installations, lifecycle commands, mutable workspace operations, live SFTP
leases and service transfers block claiming an update. Once claimed, new mutations are blocked using
the same Node row lock. Read-only observations can become temporarily unavailable.
Queued work expires if it cannot start safely. Unknown mutation outcomes must be
reconciled before updating; they are never assumed successful.

Completion requires the new process to pass local checks and a matching new Agent
version on the Panel connection. A failed candidate restores the exact previous
directory and verifies it again. A failed or unconfirmed rollback keeps the node
update reservation active. Do not delete the journal or clear a database lock to
force another install. Restart the **same** supervisor with its protected state;
its recovery path restores and verifies the previous release. Run it under the
supplied OS service/task so process failures restart automatically. If the Panel
is unavailable beyond the bounded health deadline, the supervisor exits safely
and the OS service retries; containers retain their state.

The durable local `active.json` journal and database operation/history survive
browser and backend restarts. Poll/report retries never replay installation.
Logs exposed in the Panel are allowlisted phase/time/progress records, not raw
daemon stdout or credentials. Host logs should remain private because existing
Agent diagnostics may contain operational details.

## Publishing an installable release

The release workflow builds Windows/amd64, Linux/amd64 and Linux/arm64 agents,
their Linux workspace/SFTP helpers, and updater executables. It requires the
protected `AGENT_UPDATE_SIGNING_KEY` repository secret (PKCS#8 Ed25519 PEM).
The signer refuses a private key that differs from the reviewed public key.
`cmd/sign-agent-release` produces `agent-update.json` and `agent-update.sig` over
the exact manifest bytes. The release includes individual binary assets matching
the manifest as well as manual-install archives and checksums.

The signing job fails if the key or any required binary is absent. Existing
historical releases without signed assets remain detectable but cannot be
installed through this mechanism. Tags and source archives are not update packages.
The supervisor itself is deliberately updated by the host operator, outside the
Agent child switch. Automatic **installation** is not enabled in this first
version: detection is automatic, execution requires the reviewed plan.

## Validation boundaries

Tests cover signature rejection, wrong hashes, exact helper membership, exclusive
locks, bounded downloads, persisted journals, real child-process switches and an
unhealthy candidate rollback. Panel database tests cover concurrent requests,
cross-node isolation, credential rejection, reconnect confirmation and unknown
outcomes. These do not replace a final release smoke test using the real published
signed artifacts and the production host's service account/Docker permissions.
