# Arcane plugins

Plugins for [Arcane](https://getarcane.app/). See the
[plugin documentation](https://getarcane.app/docs/plugins) for installing,
configuring and building plugins.

Add this repository as a registry in Arcane
(**Plugins (Preview) → Manage → Manage Registries**) using
`https://github.com/sternik/arcane-plugins`, or install a plugin ZIP from the
latest release.

How the GitHub registry URL works: Arcane recognizes `github.com/<owner>/<repo>`
and reads `index.json` from the latest stable release
(`https://github.com/<owner>/<repo>/releases/latest/download/index.json`).
The release must contain `index.json` and the ZIP files referenced by it. For a
different domain (like `https://plugins.getarcane.app/`), the registry URL must
serve `index.json` directly.

## Plugins

| Plugin | Description |
| --- | --- |
| [npm-sync](plugins/npm-sync) | Manage Nginx Proxy Manager proxy hosts from Arcane containers. |

## Development

Requires Go 1.27+, Node.js 26, and `arcane-cli` with plugin support.

```bash
npm ci
npm run check        # type-check plugin pages
npm run generate     # build plugin pages, ZIPs and build/index.json
scripts/each-plugin.sh go test ./...
```

Each folder in `plugins/` is one plugin; its directory name must match the
plugin `ID` in `main.go`. The `generate` script builds every plugin into
`build/` as `<id>-<sha256>.zip` and writes `build/index.json`.
