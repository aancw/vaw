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

Independent review found and prompted regression fixes for initialization symlinks, flag precedence, encoded preview subpaths, private heading metadata, malformed comment fences, Unicode filesystem routes, subpath backlinks and nested linked images.

Not validated: clean Linux without SDKs; official release downloads/checksums; bootstrap corruption/failure cases; Cloudflare Pages/Workers native Git deployments, production/preview behavior; GitHub Pages; large-vault benchmarks; full keyboard/screen-reader/browser compatibility. Those remain roadmap milestones.
