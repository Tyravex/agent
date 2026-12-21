# Deduplicated backup implementation

The operator guide is maintained in [Tyravex documentation](https://github.com/Tyravex/docs/blob/main/administration/backups.md).

- internal/backupstore owns direct, bounded Restic process execution and OS-backed locking.
- internal/workspacefs/backups_storage.go adapts snapshot storage to validated tar downloads and restores.
- internal/installation/workspace.go binds the operator-provided Linux executable read-only into a network-isolated helper.
- Restic credentials and repositories are isolated in each existing labeled service backup volume.
- Full-volume scope and Minecraft network normalization still use the existing restore policy.

Run unit tests normally. Set TYRAVEX_TEST_RESTIC_BINARY to a native verified Restic executable for real repository tests. The opt-in TestDeduplicatedBackupsDocker requires TYRAVEX_BACKUP_DOCKER_TEST=1, TYRAVEX_WORKSPACE_HELPER and TYRAVEX_RESTIC_HELPER pointing to verified Linux binaries. It creates and removes only uniquely labeled test resources.

Interrupted deletion is recorded before removing backup data. Such copies are marked as pending deletion and cannot be downloaded or restored. Retry the deletion to finish it; an explicitly requested repository cleanup can also finish recorded deletions. Downloads are checked against the archive checksum before the first chunk; the panel validates stream length and digest when supplied by the agent, and aborts incomplete downloads.
