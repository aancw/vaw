# vaw

vaw turns an Obsidian vault into a static website. It reads Markdown notes and YAML configuration, applies your publishing rules, and writes a site you can host on any static file service.

Read the live [vaw documentation](https://vaw.petruknisme.com/). vaw supports Obsidian links and embeds, callouts, tags, Mermaid diagrams, math, full-text search, backlinks, and note graphs. See the [Obsidian compatibility guide](docs/obsidian-compatibility.md) for supported syntax and known limits.

## Build a site locally

You need Go 1.24 or newer. Node.js is only needed when changing the frontend or rebuilding its embedded assets.

Build the executable and initialize a publishing project:

```sh
mkdir -p bin
go build -o ./bin/vaw ./cmd/vaw
./bin/vaw init ./my-notes
```

The starter homepage is public. Edit `my-notes/content/index.md`, then add `publish: true` to other notes you want to publish. Build and preview the site:

```sh
./bin/vaw build --config ./my-notes/vaw.yaml
./bin/vaw serve --config ./my-notes/vaw.yaml
```

Open the local address printed by `serve`. The generated site is in `dist/` by default. vaw reads its settings from `vaw.yaml`; see [`vaw.yaml.example`](vaw.yaml.example) for every option and an example value.

To publish an existing vault, initialize a separate project and point it at the vault:

```sh
./bin/vaw init ./publishing --vault ~/Documents/Obsidian
./bin/vaw build --config ./publishing/vaw.yaml
```

Keep the generated output outside the vault. Publishing rules control what appears on the site, but they do not remove private notes from Git history. Review [Publishing safely](docs/publishing.md) before committing a vault to a public repository.

## Deploy with Cloudflare Pages

The [vaw-wiki repository](https://github.com/aancw/vaw-wiki) is a working example of a Markdown content repository. It includes `vaw.yaml`; Cloudflare builds the static site from that configuration.

Connect the repository to Cloudflare Pages and use these settings:

| Setting | Value |
| --- | --- |
| Framework preset | `None` |
| Build command | `go run github.com/aancw/vaw@latest` |
| Build output directory | `dist` |
| Root directory | `/` or blank |

Use a Cloudflare build image with Go 1.24 or newer. The command runs vaw's default build and reads the site title, content directory, and output directory from `vaw.yaml`; no extra environment variables or flags are needed. Go module metadata can take a little time to reflect a new vaw commit, so retry a build if it runs immediately after an update and downloads an older version. See the [Cloudflare Pages guide](https://github.com/aancw/vaw-wiki/blob/main/content/deployment/cloudflare-pages.md) for the full setup.

When vaw publishes stable releases, you can pin a version in the command, for example `go run github.com/aancw/vaw@v0.1.0`.

## Documentation

The [live vaw wiki](https://vaw.petruknisme.com/) is the canonical user guide; its Markdown source is in [aancw/vaw-wiki](https://github.com/aancw/vaw-wiki). This repository keeps a source-side copy of some guides alongside implementation, security, and validation notes. When a user-facing guide changes here, update its matching wiki page too.

## Development

```sh
go test ./...
go vet ./...
go build ./cmd/vaw
```

To change the frontend, run `cd web && npm ci && npm run check && npm test && npm run build`. The build embeds frontend assets into the Go executable. See [architecture](ARCHITECTURE.md), [roadmap](ROADMAP.md), [security](SECURITY.md), and [contributing](CONTRIBUTING.md).

## Project status

Official release binaries are not published yet. Local validation and known limits are recorded in [`docs/validation.md`](docs/validation.md). vaw is licensed under the [MIT License](LICENSE).
