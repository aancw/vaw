# Building vaw: A Technical Walk Through a Vault-to-Site Pipeline

vaw turns an Obsidian vault into a static website. Its implementation is a Go command-line program with a content pipeline, a renderer, and a staged output step. The interesting engineering work sits between reading Markdown and writing HTML: decide which documents are eligible, resolve their references against that public set, and ensure a failed run cannot replace a working site with incomplete output.

This post follows that path through the code. The examples describe the current implementation and its local validation. They do not establish release readiness, large-vault performance, or behavior on every hosting provider.

## The build has explicit boundaries

The main entry point is `internal/builder.Build`. It validates the configuration, checks that the output location is safe relative to the content directory, acquires a build lock, and then analyzes the vault. Only after analysis succeeds does it create a temporary staging directory and render the site there.

At a high level, the pipeline looks like this:

```text
vaw.yaml
   │
   ▼
config validation ──► safe output and build lock
   │
   ▼
content.Load ──► eligible notes ──► reference and asset resolution
   │
   ▼
renderer.Render ──► pages, indexes, graph data, theme assets
   │
   ▼
staged output ──► output swap ──► dist/
```

Each stage narrows what the next stage can see. The renderer receives a `content.Site` containing the notes, relationships, assets, and diagnostics selected by the content layer. Templates do not inspect the vault or decide whether a note may be published.

## Discover first, publish second

`content.Load` opens the vault through a rooted filesystem handle and walks its regular files. It skips hidden paths and symlinks, sorts discovered paths, and applies configured include and exclude globs. Markdown files are processed by a bounded worker pool; results are collected in source order so concurrency does not determine output order.

For each Markdown file, `processSourceFile` opens it relative to the vault root, checks that the opened file is still the file discovered earlier, and reads it under the configured per-file limit. It parses frontmatter and evaluates the publication mode. The default mode is explicit publication, using the `publish` frontmatter key. A note that is not eligible returns before its body is parsed into a public note model.

That ordering is the core privacy boundary. The loader registers only eligible notes, then builds a note registry from that set. Link resolution uses this registry. If a public note points to a private or missing note, the builder cannot resolve the target as a public page; it produces an unavailable-reference diagnostic instead. The private note does not become a page, search result, or relationship node as a side effect of being linked.

The same principle applies to attachments. The default asset policy is `referenced`, so the output includes allowed assets referenced by eligible notes. Other supported policies are `allowlist` and `all`. Symlink following and external asset downloads are rejected. Asset paths are validated again when copied into staging, and the copy uses a rooted handle with size and file-identity checks.

## Parse into a document model before resolving links

vaw uses Goldmark to parse Markdown into an abstract syntax tree. Its custom renderer registers handlers for Obsidian wikilinks, callouts, block anchors, inline tags, math, highlights, transclusions, headings, and task checkboxes, while standard Markdown is handled by Goldmark and its extensions.

The loader does more than convert each file directly to HTML. It first parses eligible files and registers their note metadata. Then it indexes headings and aliases, resolves links and attachments against the complete public registry, and records relationships. This two-pass shape means a note can link to another eligible note regardless of which file the directory walk encountered first.

During resolution, a wikilink may become a page link, an attachment link, or an unavailable reference. A resolved note link also contributes relationship data used for backlinks and graph views. Heading and block fragments are checked against the target note's indexed anchors. Relative Markdown links and images go through similar resolution rules, while unsafe destinations are removed and reported.

Transclusion adds a resource-bound concern: one note can embed another, which can embed a third, and so on. vaw tracks expansion depth and byte usage. The default maximum depth is eight and the default expanded-content budget is 8 MiB; both are configurable. When a limit is reached, the build records a diagnostic rather than allowing recursive expansion to grow without bound.

After resolution, vaw renders each eligible document to HTML and collects the referenced assets. The site data is sorted before it is returned, which helps keep generated output stable across runs.

## Render pages from public site data

`renderer.Render` receives the analyzed site and writes static files. It validates note routes, detects case-insensitive source-path collisions, and reserves generated routes before writing pages. That prevents a note route from overwriting a generated page such as the graph, browse, tag, or not-found page.

The renderer builds navigation, search data, relationship graph data, and tag and browse pages from the notes it received. It then renders each note page with its table of contents, neighboring notes, related notes, backlinks, and optional local graph data. The default theme assets are embedded in the executable and published with the generated site; ordinary generation does not invoke Node.js.

The output is static HTML, JavaScript, CSS, JSON data, and copied assets. JavaScript enhances search and graph controls, but the generated homepage and note content remain present in the HTML. In the local browser check, blocking JavaScript requests still left the homepage article and its note links available.

## Stage, then replace

The builder renders into a temporary directory beside the configured output. It writes metadata and hosting headers there, copies validated assets, and marks the directory as vaw-owned. Before swapping it into place, it checks the output path again.

If an output directory already exists, the builder renames it to a temporary backup and renames the completed stage into its place. If the second rename fails, it attempts to restore the backup. Temporary staging is removed on failure. This design keeps partially rendered pages away from the current site and gives the build a recovery path when the final filesystem operation fails.

An optional incremental cache sits around the same pipeline. Its input key includes the serialized configuration, the running generator's executable hash, and hashes of the content and theme inputs. A cache hit is accepted only after the output manifest and output files are checked. The cache can skip an unchanged complete build; it does not provide HTML for a changed input.

## Configuration is part of the interface

`vaw.yaml` is decoded with strict known-field checking, so a misspelled option does not silently become a no-op. Defaults cover common publishing choices: explicit publication, referenced assets, a default theme, search, navigation, graph data, and local preview settings. Site titles and other public metadata remain configurable.

A small configuration might look like this:

```yaml
site:
  title: "Field Notes"
  language: "en"

content:
  directory: "content"
  include:
    - "**/*.md"
  exclude:
    - "Private/**"

output:
  directory: "dist"

publishing:
  mode: "explicit"
  frontmatter_key: "publish"
  strict: true
```

The config controls which Markdown files are considered and how publication is decided. The frontmatter flag controls whether an individual note enters the publishable set. Keeping those controls separate makes bulk folder rules possible without moving privacy decisions into templates.

## What has been checked

The current validation record covers a local macOS ARM64 run: `go test ./...`, `go vet ./...`, race-instrumented tests, and a native build with the theme embedded. A sample site had three public notes, five internal relationships, and one referenced text attachment. It exercised technical Markdown such as code blocks, tables, checklists, folders, and backlinks.

The browser inspection covered desktop and mobile dimensions. Automated axe checks on the sample homepage and technical pages found zero final violations, with one incomplete contrast rule for decorative menu and theme glyphs. This is not a complete WCAG conformance audit. An empty-environment run showed the native macOS executable did not need Go, Node, or other build tools to generate the sample. It was not a clean Linux release test.

Several important checks remain open: clean Linux smoke tests, official release binaries and checksums, bootstrap failure cases, real Cloudflare or GitHub Pages deployment behavior, large-vault benchmarks, and full keyboard, screen-reader, and browser testing. Obsidian compatibility also has unfinished areas, including deeper block and heading resolution and bounded transclusion edge cases. Those are roadmap items, not verified capabilities.

The current design keeps the critical decisions visible in code: select eligible content before building public relationships, resolve references against that selected set, render into a stage, and replace output only after the build succeeds. The next step is to extend coverage around those boundaries and collect evidence for the environments that have not yet been tested.
