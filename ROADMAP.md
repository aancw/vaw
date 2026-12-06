# Development roadmap

The repository already contains the generator, Obsidian rendering, search and graph pages, local preview, and build caching. This roadmap tracks remaining release and hardening work. The [validation record](docs/validation.md) describes what has been checked locally and what remains unverified.

## Core static generator — implemented and locally validated

Deliver Go CLI, strict YAML config, frontmatter, explicit/implicit publication, deterministic discovery and routes, safe Markdown, basic wikilinks and attachment resolution, embedded default theme, file explorer and syntax highlighting. Validate private sentinels, unsafe paths/HTML/URLs, collisions, stale output removal, failed-build preservation and root/subpath navigation. Inspect desktop and mobile output.

Local evidence is recorded in [docs/validation.md](docs/validation.md). The compatibility matrix defines the supported subset. Local checks do not certify untested vault sizes, release artifacts, or hosting platforms.

## Release and deployment — remaining

Cross-compile six targets; smoke-test release executables in a Linux environment without Go or Node; generate SHA-256 manifests and provenance; implement `vaw.lock`, verified bootstrap (including corrupt-cache and failed-download tests), independent starter repository, CI and release automation. No placeholder integrity values. Test Cloudflare native Git production/preview deployments when account access is available; document local-only evidence otherwise.

## Obsidian compatibility — ongoing

Complete heading/block resolution, transclusion with bounded recursion, nested/collapsible callouts, highlight/tags/dimensions, local Mermaid/math assets. Test private embeds and resource exhaustion; expand the compatibility matrix. Never execute plugins or scripts.

## Knowledge navigation — ongoing

Search ranking/fuzzy matching and keyboard dialog; graph and local graph from resolved public relationships; tag pages, lazy accessible previews, related notes, TOC refinements. Benchmark large indexes, graph loading and accessibility.

## Developer experience — ongoing

fsnotify preview/live reload, correct incremental cache invalidation, `doctor`, verified explicit `upgrade`, theme template overrides, deployment initialization, optional public export. Build policy changes must invalidate all affected artifacts.

## Production hardening — remaining

Synthetic 100/1,000/10,000/50,000-note benchmarks, fuzzing, browser tests, WCAG review, release provenance, reproducible builds, deployment evidence and complete documentation. No performance superiority claims without measurements.
