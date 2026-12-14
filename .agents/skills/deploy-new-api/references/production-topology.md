# Deployment topology

This is a last-known snapshot from 2026-09-05. Verify every mutable value on the host before using it. Values in this file are discovery hints, not permission to change a server.

## Deployment host selection

Confirm the target before every deployment. The release branch is part of the target contract and must not be inferred from the checked-out branch.

| Environment | SSH alias | Host | Deployment scope |
| --- | --- | --- | --- |
| Development/test | `aliyun` | Verify from local SSH config | Deploy the configured development branch (normally `master`). The remote test service and local development process both use `NODE_TYPE=master` and share the Aliyun test PostgreSQL/Redis; keep those services isolated from production. |
| Production | `ikun.love` | `64.90.0.95` (verify live; SSH alias is authoritative) | Deploy only `origin/ikun.love` to `https://ikun.love` using the existing `ikun-new-api` Compose stack. |

## Service map

### `ikun.love`

The live inspection on 2026-09-05 found the following topology. Re-check it before every release because Compose names and image tags are mutable.

| Role | Last-known value | Required behavior |
| --- | --- | --- |
| SSH alias | `ikun.love` | Use this alias for all remote commands for this target. |
| Host | `64.90.0.95` | Verify DNS and SSH identity before a production write. |
| Release branch | `ikun.love` | Fetch and compare local, tracking, and live `origin/ikun.love` SHAs; never substitute `master` or a feature branch. |
| Public site | `https://ikun.love` | Verify `/api/status` and at least one changed public route after local health passes. |
| Deploy directory | `/opt/new-api` | Preserve `.env`, `data`, and `logs`. |
| Compose files | Discover from the running app | Use the existing files in order and recreate only the `new-api` service with `--no-build --no-deps`. |
| Compose project | `ikun-new-api` | Do not change the project name or recreate its data services. |
| App image tag | `new-api:ikun` | Preserve the current image under a rollback tag before switching. |
| App service | `new-api` | Recreate only this service. |
| App container | `ikun-new-api` | Check health and runtime binary after switching. |
| App port | `127.0.0.1:3000` | Check `/api/status` locally. |
| Runtime env | `.env`, mode `600` | Never display or replace secret values. |
| Docker network | `ikun-new-api-network` | Reuse it; do not create a second database network. |
| PostgreSQL | `ikun-new-api-postgres` | Must be running and healthy before switching the app. |
| Redis | `ikun-new-api-redis` | Must be running before switching the app. |

Build the frontend and Go binary on the workstation. Do not run multi-stage Docker builds on the production host.

## Read-only baseline

List candidate containers with their Compose project and service labels. Set `app_container` to the verified application container and inspect only the relevant metadata. Check the Compose paths and working directory on the host. The binary release script applies to deployments defined by a single Compose file.

```bash
docker ps -a --format '{{.Names}} {{.Image}} {{.Status}} {{.Label "com.docker.compose.project"}} {{.Label "com.docker.compose.service"}}'
docker inspect "$app_container" --format 'project={{index .Config.Labels "com.docker.compose.project"}} service={{index .Config.Labels "com.docker.compose.service"}} workdir={{index .Config.Labels "com.docker.compose.project.working_dir"}} files={{index .Config.Labels "com.docker.compose.project.config_files"}}'
docker inspect "$app_container" --format 'image={{.Config.Image}} {{range $network, $settings := .NetworkSettings.Networks}}network={{$network}} {{end}}'
docker port "$app_container"
```

Identify the PostgreSQL and Redis containers used by the application using the existing deployment configuration and Docker network metadata without displaying `.env`, connection strings or credentials. With the deployment directory, app container, app image tag, dependency containers, and local status URL set to their verified values, check the release baseline.

```bash
cd "$deploy_dir"
printf 'commit='; cat .deploy-commit 2>/dev/null || true
printf 'release='; cat .deploy-release 2>/dev/null || true
docker inspect "$app_container" --format 'image={{.Config.Image}} id={{.Image}} status={{.State.Status}} health={{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}} restarts={{.RestartCount}}'
docker inspect "$postgres_container" --format 'status={{.State.Status}} health={{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}'
docker inspect "$redis_container" --format 'status={{.State.Status}}'
docker image inspect "$app_image_tag" --format 'id={{.Id}} revision={{index .Config.Labels "org.opencontainers.image.revision"}} release={{index .Config.Labels "com.new-api.release"}}'
curl -fsS "$local_status_url"
```

Do not use `docker compose down`. Do not restart Docker as part of a normal release.
