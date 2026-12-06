# Cloudflare Pages

vaw emits ordinary static HTML and assets. The repository includes a pinned-release bootstrap for Cloudflare's Linux build environment, but official vaw releases and an account-backed deployment have not yet been verified.

The [official Pages Git integration guide](https://developers.cloudflare.com/pages/get-started/git-integration/) documents automatic builds after GitHub/GitLab pushes, a configurable production branch, and branch preview deployments. As of December 5, 2026, it recommends Workers Builds for new Git-connected apps while retaining Pages setup instructions. See the separate [Workers notes](cloudflare-workers.md).

After an official release exists and the content repository has been pinned with `vaw upgrade --version vX.Y.Z`, use these Pages settings:

```text
Framework preset: None
Production branch: main
Build command: bash build.sh
Build output directory: dist
Root directory: /
```

The included `build.sh` reads the committed version-specific checksums, detects the runner platform, rechecks cached binaries, downloads into a temporary file, verifies SHA-256 before execution, and exits on errors. The starter lock is intentionally unconfigured until a real release exists; do not use these instructions as evidence that a release URL works. Checksums downloaded beside an executable detect corruption, but do not independently establish authenticity.

[Build configuration](https://developers.cloudflare.com/pages/configuration/build-configuration/) documents `CF_PAGES_BRANCH`, `CF_PAGES_URL` and `CF_PAGES_COMMIT_SHA`. Production/preview detection must compare against an explicitly configured production branch; do not infer privacy from a preview hostname. Relative site navigation allows preview domains. Preview indexing suppression is not implemented; set host response headers or avoid public previews if indexing is not wanted. Preview URLs are not private by default.

Native Git integration does not require a deployment API token in the content repository. It requires connecting the repository in the Cloudflare dashboard. No runtime Functions/database are needed. The exact download/checksum utility inventory has not been tested in an actual Pages build image.

Optional direct upload after building locally:

```sh
vaw build
npx wrangler pages deploy ./dist
```

Wrangler is an optional deployment tool, never a generator/runtime dependency. Do not enable competing automatic deployment mechanisms by default.
