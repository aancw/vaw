# Troubleshooting

| Symptom | Check |
| --- | --- |
| No notes generated | Default explicit mode requires Boolean `publish: true`; review include/exclude rules |
| Build refuses output | Keep output outside the vault; choose empty output or an existing generator-owned directory |
| Symlink path rejected | Use real paths for vault and output; on macOS `/tmp` and `/var` are symlink aliases, so use their `/private/...` paths when needed |
| Unknown config field | Phase 1 supports the schema in configuration.md, not all proposed product options |
| Broken/ambiguous links | Run `vaw check`; qualify duplicate note names with a vault-root path |
| Missing attachments | Reference the file, check exclusions and supported extensions, or configure `assets.search_paths` (with `assets.dynamic: true`) or `assets.static_paths` (with `assets.static: true`); symlinks and SVG are rejected |
| Assets fail under a subpath | Set `site.base_url` before generation and serve output at that path |
| Preview still shows old notes | Check rebuild diagnostics, filesystem watcher support and which output your host serves; NFS/SMB may not provide file notifications |
| Build fails after unpublishing | Failed builds preserve prior output; resolve diagnostics and require a successful rebuild before deployment |
| Private content committed | Remove exposure, rotate any credentials, review history/caches/deployments; publishing rules do not protect Git history |
| Release/checksum errors | Confirm an exact published tag is pinned, review repository/filename/digest, and retry; never bypass verification or substitute placeholders |
| Unsupported Obsidian syntax | Consult compatibility matrix; plugins/scripts are intentionally never executed |

For a failed build after a machine crash, sibling `.vaw-previous-*` directories may contain the previous complete site. Inspect them manually before recovery or deletion. Do not delete unknown directories or point output at your home directory.

A `.vaw-build-*.lock` directory means another build owns the destination, or a previous process crashed. Confirm no active build uses that output before removing the empty lock directory. Do not weaken the output ownership marker checks.
