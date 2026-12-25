# Deployment target discovery

This reference describes how to discover a deployment target. It does not assign branches, roles, or domains to servers. Confirm the branch and target server explicitly for every deployment, then verify mutable host state live.

## Read-only discovery

Use the explicitly selected SSH alias or IP for remote commands. Before deciding whether this is a new installation or an update, inspect the host for New API processes, systemd units, Docker/Compose containers, deployment directories, and reverse-proxy virtual hosts. Do not print environment files or credentials. If an existing service is found, inspect only its effective NODE_TYPE value and relevant public hostname mapping.

If an existing New API service is only being updated, retain the live configured domain and master/slave role without asking. If its public hostname matches the SSH alias, keep that mapping unchanged. For a new instance, ask for any missing domain and node role before installing or exposing it.

## Baseline the live service

Record only non-secret values needed for the release: selected branch and full commit, server identity, service manager, deployment directory, application process/container, effective node role, listening port, health URL, public hostname, and dependency service/container names and health. Check the service manager configuration and deployment files without displaying secrets. Confirm the active app, PostgreSQL, Redis, and proxy paths before changing anything.

For public routes, check live DNS and verify the domain currently resolves to the selected target or an intended proxy. A historical snapshot or SSH alias is not proof of current DNS. Preserve existing data services, networks, ports, and unrelated applications.

## Release constraints

Build the exact verified branch tip on the workstation. Choose a deployment method that matches the discovered supervisor. The bundled `deploy-binary.sh` is for a verified single-file Docker Compose application. Do not use it for a systemd/binary service or introduce Docker to fit the script. Keep the old application artifact or image available until health checks pass, and roll back only the application service if validation fails.
