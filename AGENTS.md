## Project context

The app and executable are `vaw` (vaultweb); the upstream repository is
`github.com/aancw/vaw`. Keep published site titles configurable.

Use `rtk` for shell commands. Run `go test ./...`, `go vet ./...`, and build
`./cmd/vaw` after changes. Source Markdown is read-only input.

Implementation proceeds through the phases in ROADMAP.md. Do not describe
planned features, release artifacts, or external deployments as verified.
Security boundaries belong in the content pipeline and builder, not templates.
Only eligible notes may enter public indexes and relationship data. Never copy
the whole vault. Reject symlinks and unsafe output paths; stage builds before
replacing generator-owned output. Failed builds must preserve previous output.

Configuration uses `vaw.yaml`; future release locks will use `vaw.lock`.
The executable embeds the default theme. Contributor tools must not become
dependencies of ordinary offline generation.

Commit each completed, validated roadmap milestone. Use descriptive feature
messages (Conventional Commits) without phase numbers or phase labels.
