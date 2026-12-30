# npm-sync — Nginx Proxy Manager sync

Arcane plugin that manages [Nginx Proxy Manager](https://proxymanager.com)
(Proxy Manager) proxy hosts from running Docker containers.

- **Refresh (sync)** only reads containers and the Proxy Manager and shows the
  preview.
- **Edit → Save** creates or updates the proxy host in the Proxy Manager and
  stores the override by container name.
- **Delete proxy host** in the edit form removes the host belonging to the
  container (two clicks to confirm).

See [Arcane](https://getarcane.app/) and the
[Arcane plugin documentation](https://getarcane.app/docs/plugins) for
installing and configuring plugins.

## Settings

- **Proxy Manager API URL** — base API URL; `/api` is appended when missing.
- **E-mail / Password** — Proxy Manager admin credentials (verified before
  saving).
- **Base domain** — every container gets a subdomain under this domain.
- **Forward mode** — host address + published port, or container IP + internal
  port.
- **Host address** — optional; empty picks the most common `forward_host` from
  existing proxy hosts.
- **Docker network** — only shown in container mode.

Settings and messages are Polish when Arcane's interface language is Polish,
English otherwise.

## Naming and visibility

- Compose project name is used for auto-named containers
  (`tools-tools-1` → `tools`); when the project name is already a container,
  the compose service is used (`metrics-worker-1` → `worker`). Other
  containers use their sanitized container name.
- In a compose project with several web containers only the primary service is
  suggested; others stay hidden as secondary until edited or enabled with
  `arcane.proxy.enable=true`.
- Containers without a TCP port are not listed. **Show all** reveals
  `not-published`, `skipped`, `secondary` and `other host` rows.
- Existing proxy hosts are matched by domain or by the same
  `scheme://host:port`; ambiguous ports and schemes are resolved from an
  existing host when possible.
- Edit checks hostname and alias availability live: free, used by a proxy host,
  already on this container's host, or used by another container.

## Labels

| Label | Effect |
| --- | --- |
| `arcane.proxy.enable=false` | Skip the container. |
| `arcane.proxy.enable=true` | Opt a secondary compose service in. |
| `arcane.proxy.host` | Subdomain or full domain. |
| `arcane.proxy.domain` | Full domain under the base domain. |
| `arcane.proxy.port` | Container internal port. |
| `arcane.proxy.scheme` | `http` or `https`. |
