# Local validation record

Phase 1 was exercised on macOS ARM64 with Go 1.27.4. This is local evidence, not release certification or actual hosting-provider validation.

- `go test ./...`: unit, rendering, configuration, publication, asset and staged-build integration tests.
- `go vet ./...`: static analysis.
- `go test -race ./...`: race-instrumented tests.
- `go build -trimpath -o bin/vaw ./cmd/vaw`: native executable with embedded theme.
- Sample site: three public notes, five internal relationships, one referenced text attachment, no diagnostics. Source notes include technical commands, highlighted Go, tables, checklists, folders and backlinks.
- Executable generation with an empty environment and `PATH=/nonexistent`: successful on macOS, demonstrating that this built binary did not need to invoke Go, Node or other build tools. This is not a clean Linux release test.
- Browser inspection at 1440×1000 and 390×844: note navigation, syntax-highlighted technical content, mobile explorer, collapsible TOC and theme switching. Mobile document width equaled viewport width. Closed mobile navigation was inert. Actual screenshots are in `docs/screenshots/`.
- With JavaScript requests blocked, the homepage still contained all three note links and its article; controls requiring JavaScript were hidden.
- Automated axe WCAG 2 A/AA audits on the sample homepage and technical pages: zero final violations, one incomplete contrast rule for decorative menu/theme glyphs. This is not a complete WCAG 2.2 AA conformance audit.

## Parallel rendering and page-level incremental cache

Exercised on macOS ARM64 with Go 1.27.5 on December 26, 2026 UTC. This is
local evidence, not release certification.

- `go test ./...`: 131 tests pass, including parallel-render determinism and
  page-reuse tests. `go test -race ./internal/renderer/ ./internal/builder/`:
  39 tests pass.
- Changed-note rebuild: pages whose rendered inputs are unchanged are copied
  from the previous output after a hash check, and edited, neighbor-affected,
  or unpublished pages are re-rendered or removed. The bench reports page
  hits and misses for the changed build.
- `go run ./cmd/vaw-bench --sizes 1000` (median of three runs): cold 1,266 ms,
  warm 132 ms, changed-note 961 ms with 2,011 page hits and 4 misses. A
  same-machine A/B against the previous commit measured changed builds of
  3,057 and 3,611 ms, so the changed build is faster now, not slower. The
  10,000- and 50,000-note rows in `docs/performance.md` predate this change
  and were not re-run.
- Manual check with a two-note vault: editing one note kept the other note's
  page byte-identical and updated the edited page.

Not validated by this change: clean Linux without SDKs; official release
downloads/checksums; bootstrap corruption/failure cases; Cloudflare
Pages/Workers native Git deployments; GitHub Pages; full keyboard/screen-reader
browser compatibility.

