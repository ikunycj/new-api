---
name: deploy-new-api
description: Build, deploy, verify, diagnose, and roll back QuantumNous/new-api from the workstation to a user-selected SSH host. Use for releases, remote service discovery, artifact upload, health checks, and rollback while preserving the host's service manager and data services.
---

# Deploy new-api

Deploy the latest commit from the branch explicitly selected for this deployment. Build on the workstation, discover the selected host's current New API service and supervisor, and preserve its data services and unrelated services.

## Confirm deployment inputs

For every deployment, require an explicit branch and target server in the current request or ask for whichever is missing. The target can be an SSH alias or IP address. Do not infer either from the checked-out branch, old host-to-branch mappings, DNS, or previous deployments. Set the selected target as deployHost and use it consistently for all remote commands.

Once the server is explicit, perform read-only discovery before asking about domain or role. Check whether a New API service exists, its supervisor, public reverse-proxy hostnames, and effective node role. If an existing service is only being updated, reuse its live domain and role without asking. For a new service, ask only for any missing domain and/or master/slave role before creating it. Inspect only the effective NODE_TYPE value and do not display unrelated environment variables or secrets.

For production, require explicit authorization before a remote write, image retag, service/container recreation, or production restart. Check live DNS before a deployment that changes or relies on a public route.

## Require the latest target branch

Deploy only the latest commit on the explicitly selected branch. Before building or uploading anything, fetch that branch and require all three SHAs to be identical:

- local `refs/heads/<branch>`
- fetched `refs/remotes/origin/<branch>`
- live `refs/heads/<branch>` returned by `git ls-remote origin`

Stop if the local branch is missing, any SHA differs, the remote query fails, or the worktree contains uncommitted changes that are intended for the release. Never deploy another branch, a tag, an arbitrary commit, or a locally ahead/behind target branch. Build the verified SHA from a detached clean worktree; do not require switching the user's current worktree to the release branch.

## Load the right context

- Read [references/deployment-playbook.md](references/deployment-playbook.md) before preparing or deploying a release.
- Read [references/target-discovery.md](references/target-discovery.md) before any server command. It contains a discovery checklist, not a fixed host list. Verify the selected host live state.
- Read [references/incident-recovery.md](references/incident-recovery.md) when Docker returns EOF, the host is memory-constrained, the app restarts unexpectedly, or dependencies are not ready.

## Enforce the safety contract

1. Require the selected branch and server in the current conversation before deployment. For production, also require explicit authorization before a remote write, image retag, container/service recreation, or production restart. Read-only inspection and local builds are allowed after the server is selected.
2. Inspect repository instructions and `git status` first. Preserve unrelated dirty files; build only the verified latest commit on the selected target branch from a detached clean worktree.
3. Never print, upload, replace, or commit `.env` values. Preserve the discovered deployment directory, data, and logs.
4. Reuse the verified service manager, Compose project, and existing PostgreSQL, Redis, and network. Keep data services running during an application release. Do not introduce Docker merely to fit a host into the Compose release script.
5. Never run a source or multi-stage Docker build on the target host. Build on the workstation.
6. Keep the previous application artifact or image available until the new release passes local and public checks.
7. Verify every destructive cleanup target is inside the expected temporary directory before removal.

## Execute the release

1. Fetch the selected branch, verify the local branch, `origin/<branch>`, and live remote branch resolve to the same SHA, and use only that SHA as the release commit. Stop on any mismatch.
2. Use `scripts/build-release.ps1` on Windows or `scripts/build-release.sh` on macOS/Linux to create a detached worktree, install the exact locked frontend dependencies in that worktree, build the frontend, cross-compile the Linux binary, and emit a SHA-256 manifest plus archive.
3. Inspect the artifact's ELF magic, `go version -m` metadata, commit, and SHA. Upload only the artifact archive and remote deploy script.
4. Verify the uploaded archive SHA before extraction. Run the binary with --help and validate the candidate before switching it into service. Wrap it into an image only for the Compose deployment path.
5. If discovery confirms a single-file Docker Compose application, use `scripts/deploy-binary.sh` with its verified Compose and dependency names. It preserves the current image as a rollback tag, replaces `/new-api` in a stopped temporary container, commits a candidate image, smoke-tests it, recreates only the app service, and rolls back if local health fails. For another supervisor, use a method that updates only the existing application while preserving its startup configuration and dependencies. If the available script does not support the discovered layout, do not force the host into the Compose path.
6. Verify the running artifact identity, application health, relevant dependency health, local status, public status, and the changed public route. Use checks appropriate to the discovered supervisor.
7. Update only `.deploy-commit`, `.deploy-release`, and any deliberately maintained source snapshot after success. Remove temporary archives/worktrees only after verification; retain the rollback image.

## Use the scripts

Run the local preflight without creating anything, passing the branch explicitly selected for this deployment:

```powershell
$repoRoot = git rev-parse --show-toplevel
& "$repoRoot\.agents\skills\deploy-new-api\scripts\build-release.ps1" -Branch <branch> -ValidateOnly
```

Build an exact revision:

```powershell
$repoRoot = git rev-parse --show-toplevel
& "$repoRoot\.agents\skills\deploy-new-api\scripts\build-release.ps1" -Branch <branch> -Commit <verified-branch-sha>
```

On macOS/Linux, use the equivalent shell script:

```bash
bash .agents/skills/deploy-new-api/scripts/build-release.sh \
  --branch <branch> --commit <verified-branch-sha>
```

Display remote deploy arguments:

```bash
bash deploy-binary.sh --help
```

For a Compose deployment, set these values from the verified live application stack before using this example.

```bash
bash deploy-binary.sh \
  --archive ./<archive-name> --archive-sha <archive-sha256> \
  --binary-sha <binary-sha256> --commit <full-commit-sha> \
  --release <short-sha>-v1 --compose-file "$app_compose_file" \
  --service <app-service> --image-tag <app-image-tag> \
  --project-name <compose-project> --network <existing-network> \
  --container <app-container> --postgres <postgres-container> \
  --redis <redis-container> --public-url https://<domain>/api/status
```

Prefer uploading the script as a file. If a multiline remote command is unavoidable, base64-encode it locally and decode it remotely to avoid PowerShell, SSH, and Bash quoting corruption.
