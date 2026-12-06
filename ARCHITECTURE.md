# Architecture

vaw is a Go static generator for Obsidian vaults. It has no production server or database. The module and intended upstream are `github.com/aancw/vaw`.

## Phase 1 boundaries

`internal/config` loads defaults, a strict YAML schema, supported environment overrides, and validates values. CLI flags override the resulting configuration. Paths from a config file are relative to that file; environment and flag paths are relative to the working directory.

`internal/content` discovers source files without following symlinks, parses frontmatter, applies publication policy, registers eligible notes, resolves public references and permitted attachments, and renders Markdown through Goldmark. The public model contains no private-note bodies or frontmatter maps. Relationships are constructed from eligible notes only. Diagnostics for blocked targets must not disclose excluded metadata. Markdown rendering disables raw HTML and unsafe URL schemes. SVG publication is rejected in this phase.

`internal/renderer` owns HTML templates and embedded CSS/JavaScript. Each note has an independent static document. Navigation, content, and backlinks work without JavaScript. Enhancements use local assets. The renderer owns generated routes; the content registry rejects collisions with those routes. Owners may supply trusted custom CSS; arbitrary note HTML is not trusted configuration.

`internal/builder` validates output ownership and isolation, analyzes content, renders into a sibling staging directory, copies only selected assets, then replaces output. Existing non-empty output must have a valid `.vaw-output` marker. Output cannot be the vault, inside the vault, or its ancestor. A failed build leaves previous output in place. Replacement uses two renames with rollback: it is not a cross-platform atomic directory exchange and a process crash between renames can leave a recoverable `.vaw-previous-*` directory. Do not run simultaneous builds against one output directory.

`internal/cli` uses Cobra for build/check/inspect/stats/init/config/version and a simple local preview. Watch mode, live reload and incremental caching belong to Phase 5. No empty packages are created for later phases.

## Tradeoffs

- Use Goldmark v1 for a mature AST API and extensions; use Chroma v2 for build-time code highlighting. Cobra provides help/completion and YAML v3 provides strict field decoding. Versions are pinned in go.mod/go.sum. No runtime content fetches or update checks occur.
- Full staged rebuilds prioritize privacy and stale-file removal. Caching requires dependency-aware invalidation, not partial file overwrites.
- Asset discovery is reference-driven. Unsafe active formats and unknown extensions fail closed rather than copying arbitrary vault files.
- Preserve folder paths in deterministic slugs and diagnose ambiguous basenames. Do not silently pick a candidate. Case-folded output collisions fail even on case-sensitive hosts.
- Embed small local theme assets directly. A TypeScript build pipeline will be introduced when frontend complexity warrants it; Node is not necessary for Go builds in Phase 1.
- Do not generate a pretend release lock. Phase 2 needs actual release filenames/checksums and a tested bootstrap before initialization can pin artifacts.
- The generator, official starter template, and user content repositories have separate lifecycles. `starter/` currently provides local sample content; it is not yet a separately published GitHub template repository.

## Research references

Reviewed December 5, 2026:

- [Goldmark](https://github.com/yuin/goldmark): AST extensions and safe rendering by default; do not enable `WithUnsafe`.
- [Chroma](https://github.com/alecthomas/chroma) and [Cobra](https://github.com/spf13/cobra): stable Go libraries with no frontend toolchain requirement.
- [Obsidian internal links](https://obsidian.md/help/links) and [formatting](https://obsidian.md/help/syntax): links, display labels, vault-root paths, heading/block references. vaw's implemented subset is documented in the compatibility matrix.
- [Quartz architecture](https://quartz.jzhao.xyz/advanced/architecture): phased parsing, transformation, filtering and emission are useful references. vaw uses its own Go pipeline and theme.
- [Cloudflare Pages Git integration](https://developers.cloudflare.com/pages/get-started/git-integration/) and [build configuration](https://developers.cloudflare.com/pages/configuration/build-configuration/): static output and native push-triggered builds. Current guidance recommends Workers Builds for new Git-connected apps, while Pages is still documented. Runtime bootstrap utilities and real deployments have not been verified.
