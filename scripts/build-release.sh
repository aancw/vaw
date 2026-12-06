#!/usr/bin/env bash

set -euo pipefail

fail() {
  printf 'build-release: %s\n' "$*" >&2
  exit 1
}

VERSION="${1:-${GITHUB_REF_NAME:-}}"
[[ "$VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || fail "usage: scripts/build-release.sh v1.2.3 [output-directory]"
REPOSITORY="${VAW_REPOSITORY:-aancw/vaw}"
[[ "$REPOSITORY" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ && "$REPOSITORY" != *..* ]] || fail "VAW_REPOSITORY must be OWNER/REPOSITORY"
REPO_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
OUTPUT="${2:-$REPO_ROOT/dist/release/$VERSION}"
OUTPUT_PARENT="$(dirname -- "$OUTPUT")"
mkdir -p "$OUTPUT_PARENT"
OUTPUT_PARENT="$(cd -- "$OUTPUT_PARENT" && pwd -P)"
OUTPUT="$OUTPUT_PARENT/$(basename -- "$OUTPUT")"
[[ ! -e "$OUTPUT" && ! -L "$OUTPUT" ]] || fail "output already exists: $OUTPUT (choose a new path; existing files are preserved)"

command -v npm >/dev/null 2>&1 || fail "Node.js and npm are required only to compile frontend assets for a release"
printf 'Checking and compiling frontend assets\n'
(cd "$REPO_ROOT/web" && npm ci --include=dev --no-audit --no-fund && npm run check && npm test && npm run build)

STAGE="$(mktemp -d "$OUTPUT_PARENT/.vaw-release-${VERSION}.XXXXXX")" || fail "could not create staging directory"
trap 'rm -rf "$STAGE"' EXIT

build_one() {
  local goos="$1" goarch="$2" platform="$3" filename="vaw-$3"
  [[ "$goos" == windows ]] && filename="$filename.exe"
  printf 'Building %s/%s\n' "$goos" "$goarch"
  (cd "$REPO_ROOT" && CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build \
    -trimpath -buildvcs=false \
    -ldflags "-s -w -X main.version=$VERSION" \
    -o "$STAGE/$filename" ./cmd/vaw)
  [[ -s "$STAGE/$filename" ]] || fail "Go produced an empty artifact: $filename"
  if [[ "$goos" == "$(go env GOOS)" && "$goarch" == "$(go env GOARCH)" ]]; then
    "$STAGE/$filename" version >/dev/null || fail "native artifact smoke test failed: $filename"
  fi
}

build_one darwin amd64 darwin-amd64
build_one darwin arm64 darwin-arm64
build_one linux amd64 linux-amd64
build_one linux arm64 linux-arm64
build_one windows amd64 windows-amd64
build_one windows arm64 windows-arm64
cp "$REPO_ROOT/LICENSE" "$STAGE/LICENSE"
cp "$REPO_ROOT/internal/renderer/assets/THIRD_PARTY_NOTICES.txt" "$STAGE/THIRD_PARTY_NOTICES.txt"
(cd "$REPO_ROOT" && go list -m all) > "$STAGE/dependencies.txt"
[[ -s "$STAGE/dependencies.txt" ]] || fail "dependency listing is empty"
[[ -s "$STAGE/THIRD_PARTY_NOTICES.txt" ]] || fail "third-party license notices are empty"

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum < "$1" | { read -r hash _; printf '%s' "$hash"; }
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 < "$1" | { read -r hash _; printf '%s' "$hash"; }
  else
    fail "sha256sum or shasum is required to package release checksums"
  fi
}

{
  printf '{\n  "schema_version": 1,\n  "repository": "%s",\n  "version": "%s",\n  "artifacts": [\n' "$REPOSITORY" "$VERSION"
  first=1
  while IFS='|' read -r platform filename; do
    [[ -n "$platform" ]] || continue
    hash="$(sha256_file "$STAGE/$filename")"
    if [[ "$first" -eq 0 ]]; then printf ',\n'; fi
    printf '    {"platform":"%s","filename":"%s","sha256":"%s"}' "$platform" "$filename" "$hash"
    first=0
  done <<'ARTIFACTS'
darwin-amd64|vaw-darwin-amd64
darwin-arm64|vaw-darwin-arm64
linux-amd64|vaw-linux-amd64
linux-arm64|vaw-linux-arm64
windows-amd64|vaw-windows-amd64.exe
windows-arm64|vaw-windows-arm64.exe
ARTIFACTS
  license_hash="$(sha256_file "$STAGE/LICENSE")"
  dependencies_hash="$(sha256_file "$STAGE/dependencies.txt")"
  notices_hash="$(sha256_file "$STAGE/THIRD_PARTY_NOTICES.txt")"
  printf '\n  ],\n  "license": {"filename":"LICENSE","sha256":"%s"},\n' "$license_hash"
  printf '  "dependencies": {"filename":"dependencies.txt","sha256":"%s"},\n' "$dependencies_hash"
  printf '  "third_party_notices": {"filename":"THIRD_PARTY_NOTICES.txt","sha256":"%s"}\n}\n' "$notices_hash"
} > "$STAGE/release-manifest.json"

{
  while IFS='|' read -r platform filename; do
    [[ -n "$platform" ]] || continue
    hash="$(sha256_file "$STAGE/$filename")"
    printf '%s  %s\n' "$hash" "$filename"
  done <<'ARTIFACTS'
darwin-amd64|vaw-darwin-amd64
darwin-arm64|vaw-darwin-arm64
linux-amd64|vaw-linux-amd64
linux-arm64|vaw-linux-arm64
windows-amd64|vaw-windows-amd64.exe
windows-arm64|vaw-windows-arm64.exe
ARTIFACTS
  for filename in LICENSE dependencies.txt THIRD_PARTY_NOTICES.txt release-manifest.json; do
    hash="$(sha256_file "$STAGE/$filename")"
    printf '%s  %s\n' "$hash" "$filename"
  done
} > "$STAGE/checksums.txt"

mv "$STAGE" "$OUTPUT"
trap - EXIT
printf 'Packaged vaw %s release artifacts in %s\n' "$VERSION" "$OUTPUT"
