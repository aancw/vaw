# vaw

`vaw` turns an Obsidian vault into a static website. It reads Markdown and YAML, applies a publishing policy, then writes HTML, CSS, JavaScript, JSON, and selected media files. The generated site needs no server-side runtime or database.

The Go generator supports Obsidian links and embeds, callouts, tags, Mermaid and math, search, backlinks, graphs, themes, and a local preview. See the [compatibility guide](docs/obsidian-compatibility.md) for supported syntax and limits.

## Build locally

Use Go 1.24 or newer. Node.js is only needed to change frontend source or rebuild its embedded assets.

```sh
go build -o ./bin/vaw ./cmd/vaw
./bin/vaw init ./my-notes
```

The new project contains `vaw.yaml` and a sample homepage. Edit the settings and notes, then build from that config:

```sh
./bin/vaw --config ./my-notes/vaw.yaml
./bin/vaw serve --config ./my-notes/vaw.yaml
```

Running vaw without a subcommand runs `build`. It reads `vaw.yaml` from the current directory by default. The full set of options and example values is in [`vaw.yaml.example`](vaw.yaml.example).

To use an existing vault, keep its notes in place and create a separate publishing project:

```sh
./bin/vaw init ./publishing --vault ~/Documents/Obsidian
./bin/vaw --config ./publishing/vaw.yaml
```

Read [Getting started](docs/getting-started.md) and [Publishing safely](docs/publishing.md) before building from a private vault. The publishing filter controls generated output; it does not protect private notes committed to Git history.

## Cloudflare Pages

The [vaw-wiki repository](https://github.com/aancw/vaw-wiki) contains the Markdown guides, their `vaw.yaml`, and no generated site files. In Cloudflare Pages, connect that repository and set:

| Setting | Value |
| --- | --- |
| Framework preset | `None` |
| Build command | `go run github.com/aancw/vaw@latest` |
| Build output directory | `dist` |
| Root directory | `/` or blank |

Set `GOPROXY=direct` in the Pages build environment so Go resolves `@latest` from the vaw GitHub repository. Use the Pages v3 build image or set `GO_VERSION=1.24.3`. The bare command runs the default build and gets the site title, vault directory, and output directory from the wiki's `vaw.yaml`. Cloudflare creates `dist/`; generated output stays out of Git. When vaw publishes a stable Go module release, the command can be pinned to a version such as `go run github.com/aancw/vaw@v0.1.0`.

Cloudflare's [build settings](https://developers.cloudflare.com/pages/configuration/build-configuration/) select the command and output directory. See the [Pages build image guide](https://developers.cloudflare.com/pages/configuration/build-image/) for supported Go versions.

## Guides

The `docs/` directory contains the product guides and local validation record:

- [Installation and release status](docs/installation.md)
- [Configuration](docs/configuration.md)
- [CLI reference](docs/cli-reference.md)
- [Obsidian compatibility](docs/obsidian-compatibility.md)
- [Validation record and limits](docs/validation.md)

The [starter project](starter/README.md) contains local sample notes and configuration. It is not a separately published template repository.

## Development

```sh
go test ./...
go vet ./...
go build ./cmd/vaw
```

Frontend contributors can run `cd web && npm ci && npm run check && npm test && npm run build`. See [architecture](ARCHITECTURE.md), [roadmap](ROADMAP.md), [security](SECURITY.md), and [contributing](CONTRIBUTING.md).

## Status

The generator and local preview are under active development. Local validation is recorded in [docs/validation.md](docs/validation.md). Official release downloads and hosted deployments have not been verified; see the [roadmap](ROADMAP.md) for remaining work. vaw is released under the MIT License.
