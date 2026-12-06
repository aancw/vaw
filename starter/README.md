# vaw content starter

This directory is a sample content project for the vaw generator. It includes a few public notes and can be opened directly as an Obsidian vault. Site branding is configured in `vaw.yaml`.

The published `content/Examples/Rendering Gallery.md` exercises supported Markdown, Obsidian extensions, code, tables, diagrams, math, and local media for visual review. Its small media fixtures live in `content/assets/`. Large-vault performance fixtures belong outside this starter.

## Build

`vaw.lock` is deliberately unconfigured because this source repository has no published generator release yet. Once an official release exists, pin it explicitly:

```sh
vaw upgrade --version v1.2.3
bash build.sh
```

The bootstrap reads the committed lock, downloads only the matching executable, verifies its SHA-256 digest, caches verified binaries under `.vaw/bin/`, and then runs `vaw build`. It never picks a latest release. Until a release is published, build locally with the executable from this source tree:

```sh
go run ./cmd/vaw build --config starter/vaw.yaml
```

The example is not itself a separate published starter repository. The committed lock intentionally contains no fake release checksum, so `bash build.sh` fails closed until a real release has been pinned.

## Obsidian and Git

Open `content/` in Obsidian. Notes are source files and should remain untouched by generation. Commit only the content you intend to keep in the Git repository; a website publishing filter does not hide private notes already committed to a public repository.

## Cloudflare Pages

After pinning a release, connect the repository using Cloudflare Pages Git integration. Use:

```text
Framework preset: None
Production branch: main
Build command: bash build.sh
Build output directory: dist
Root directory: /
```

The current vaw repository has no published binary yet, and no hosted deployment has been verified. A publishing filter does not keep private notes out of a public Git repository.
