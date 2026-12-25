# Performance

## Run the synthetic benchmark

The developer-only `vaw-bench` command creates deterministic vaults and writes a JSON report:

```sh
go run ./cmd/vaw-bench --sizes 100,1000 --json /tmp/vaw-bench.json
```

It supports 100, 1,000, 10,000, and 50,000 notes; run larger sizes separately when investigating memory use. The synthetic vault has a chain of real wikilinks, a referenced 1 × 1 PNG, and an unpublished note containing a unique privacy sentinel. After each build, the harness scans every generated file in bounded chunks and fails if that sentinel appears. It does not include the sentinel or private note name in the JSON report.

Each vault is built three times: a cold build, an unchanged warm build, and a build after editing one note. The cache lives beside the temporary vault and output, outside both. The report records actual cache-hit results. The unchanged build reuses a verified whole-output cache. After a content edit, the build still parses every note, but pages whose rendered inputs are unchanged are copied from the previous output instead of re-rendered. The changed build therefore reports page hits and misses in the JSON. The search index, graph data, metadata and attachments are rebuilt from the current analysis.

The report includes build time in fractional milliseconds, cache-hit state, page cache hits and misses for the changed build, sampled process heap, allocations across the three build calls, generated file count and output bytes. Search and graph sizes sum their generated output directories and have availability flags. Heap sampling runs every 5 ms with samples at the start and end of the run, so short-lived peaks can be missed. JSON includes the Go version, operating system, architecture, and generation time.

## Local baseline

Measured on macOS ARM64 with Go 1.27.5 on December 26, 2026 UTC. Each size was run three times and the median is shown. These numbers describe this machine and revision; they are not stable benchmark statistics or a comparison with another generator.

| Notes | Cold build | Warm build | Changed-note build | Page hits / misses | Cache hits (cold / warm / changed) | Files | Output bytes | Search bytes | Graph bytes | Total allocated | Sampled peak heap |
| ---: | ---: | ---: | ---: | ---: | :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1,000 | 1,266.10 ms | 132.00 ms | 961.10 ms | 2,011 / 4 | no / yes / no | 3,069 | 100,053,186 | 267,518 | 740,267 | 5,439,641,544 B | 31,658,248 B |

The changed-note build still parses every note, so most of its time is parsing, not template work. Page reuse skips template execution for unchanged pages: 2,011 of 2,015 page and preview files were copied from the previous output. A same-machine A/B against the previous commit measured changed builds of 3,057 and 3,611 ms, versus 946 and 959 ms with this change, but that comparison used a different checkout and two runs each.

The rows below were measured on macOS ARM64 with Go 1.27.4 on December 5, 2026 UTC. They predate parallel rendering and page reuse, so re-run them before quoting a speedup.

| Notes | Cold build | Warm build | Changed-note build | Cache hits (cold / warm / changed) | Files | Output bytes | Search bytes | Graph bytes | Total allocated | Sampled peak heap |
| ---: | ---: | ---: | ---: | :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| 100 | 100.64 ms | 15.36 ms | 109.59 ms | no / yes / no | 361 | 8,006,877 | 26,318 | 53,022 | 155,325,256 B | 13,144,520 B |
| 10,000 | 7,957.39 ms | 1,287.09 ms | 10,076.65 ms | no / yes / no | 30,169 | 137,301,045 | 2,724,770 | 3,421,283 | 11,090,155,632 B | 133,021,704 B |
| 50,000 | 75,577.27 ms | 19,949.12 ms | 89,518.19 ms | no / yes / no | 150,609 | 662,451,090 | 13,845,889 | 16,945,233 | 55,314,669,592 B | 627,915,168 B |

The older rows were measured on macOS ARM64 with Go 1.27.4 on December 5, 2026 UTC. They predate parallel rendering and page reuse, so re-run them before quoting a speedup.

The complete machine-readable report for the 10,000- and 50,000-note runs is [`performance-results.json`](performance-results.json). Total allocated bytes are cumulative across three builds; sampled peak heap is a process-level sample and may miss short peaks.

Run a focused cached-build benchmark with:

```sh
go test -run '^$' -bench BenchmarkBuildCacheHit100Notes -benchmem ./internal/builder
```

Fuzz the bounded frontmatter, comment, slug, and glob parsers individually:

```sh
go test ./internal/content -run '^$' -fuzz FuzzFrontmatterParser -fuzztime 10s
go test ./internal/content -run '^$' -fuzz FuzzCommentStripping -fuzztime 10s
go test ./internal/content -run '^$' -fuzz FuzzSlugSegment -fuzztime 10s
go test ./internal/content -run '^$' -fuzz FuzzGlobCompiler -fuzztime 10s
```
