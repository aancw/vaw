#!/usr/bin/env bash

set -euo pipefail

fail() {
  printf 'smoke-release: %s\n' "$*" >&2
  exit 1
}

RELEASE_DIR="${1:-}"
VERSION="${2:-}"
IMAGE="${3:-ubuntu:22.04}"
[[ -d "$RELEASE_DIR" ]] || fail "usage: scripts/smoke-release.sh RELEASE_DIRECTORY v1.2.3 [local-docker-image]"
[[ "$VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || fail "an exact release version is required"
command -v docker >/dev/null 2>&1 || fail "Docker is required for the isolated release smoke test"
docker image inspect "$IMAGE" >/dev/null 2>&1 || fail "Docker image $IMAGE is not cached locally; pull it separately, then retry"

image_platform="$(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$IMAGE")"
case "$image_platform" in
  linux/amd64) current_platform=linux-amd64; filename=vaw-linux-amd64 ;;
  linux/arm64) current_platform=linux-arm64; filename=vaw-linux-arm64 ;;
  *) fail "unsupported smoke-test image platform $image_platform" ;;
esac
binary="$RELEASE_DIR/$filename"
[[ -f "$binary" && ! -L "$binary" ]] || fail "release artifact is missing: $binary"
[[ -f "$RELEASE_DIR/checksums.txt" ]] || fail "release checksums.txt is missing"

checksum_for() {
  awk -v filename="$1" '$2 == filename { print $1; found++ } END { if (found != 1) exit 1 }' "$RELEASE_DIR/checksums.txt"
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum < "$1" | { read -r hash _; printf '%s' "$hash"; }
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 < "$1" | { read -r hash _; printf '%s' "$hash"; }
  else
    fail "sha256sum or shasum is required"
  fi
}

verify_release_file() {
  local path="$1" filename="$2" expected actual
  expected="$(checksum_for "$filename")" || fail "checksums.txt does not have one entry for $filename"
  actual="$(sha256_file "$path")"
  [[ "$actual" == "$expected" ]] || fail "$filename checksum does not match checksums.txt"
}

verify_release_file "$binary" "$filename"
for sidecar in LICENSE dependencies.txt THIRD_PARTY_NOTICES.txt release-manifest.json; do
  [[ -s "$RELEASE_DIR/$sidecar" ]] || fail "release sidecar is missing: $sidecar"
  verify_release_file "$RELEASE_DIR/$sidecar" "$sidecar"
done

PROJECT="$(mktemp -d "${TMPDIR:-/tmp}/vaw-release-smoke.XXXXXX")" || fail "could not create smoke-test project"
trap 'rm -rf "$PROJECT"' EXIT
REPO_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
cp -R "$REPO_ROOT/starter/content" "$PROJECT/content"
cp "$REPO_ROOT/starter/vaw.yaml" "$PROJECT/vaw.yaml"
cp "$REPO_ROOT/starter/build.sh" "$PROJECT/build.sh"
mkdir -p "$PROJECT/.vaw/bin/$VERSION"
cp "$binary" "$PROJECT/.vaw/bin/$VERSION/$filename"

{
  printf 'schema_version=1\nrepository=aancw/vaw\nversion=%s\n' "$VERSION"
  while IFS='|' read -r platform artifact; do
    digest="$(checksum_for "$artifact")" || fail "checksums.txt does not have one entry for $artifact"
    printf 'artifact.%s=%s:%s\n' "$platform" "$artifact" "$digest"
  done <<'ARTIFACTS'
darwin-amd64|vaw-darwin-amd64
darwin-arm64|vaw-darwin-arm64
linux-amd64|vaw-linux-amd64
linux-arm64|vaw-linux-arm64
windows-amd64|vaw-windows-amd64.exe
windows-arm64|vaw-windows-arm64.exe
ARTIFACTS
} > "$PROJECT/vaw.lock"

docker run --rm --pull=never --network none --read-only \
  --tmpfs /work:rw,exec,nosuid,nodev,size=768m \
  --mount "type=bind,source=$PROJECT,target=/input,readonly" \
  --env "VAW_SMOKE_VERSION=$VERSION" \
  --env "VAW_SMOKE_FILENAME=$filename" \
  --env "VAW_SMOKE_PLATFORM=$current_platform" \
  --entrypoint /bin/bash "$IMAGE" -euc '
    mkdir -p /work/project /work/tmp
    cp -R /input/. /work/project/
    chmod 0755 "/work/project/.vaw/bin/$VAW_SMOKE_VERSION/$VAW_SMOKE_FILENAME"
    export PATH=/usr/bin:/bin TMPDIR=/work/tmp
    container_arch="$(uname -m)"
    case "$VAW_SMOKE_PLATFORM/$container_arch" in
      linux-amd64/x86_64|linux-amd64/amd64|linux-arm64/aarch64|linux-arm64/arm64) ;;
      *) echo "Container runtime architecture does not match release artifact" >&2; exit 1 ;;
    esac
    ! command -v go >/dev/null 2>&1 || { echo "Go unexpectedly present in smoke environment" >&2; exit 1; }
    ! command -v node >/dev/null 2>&1 || { echo "Node.js unexpectedly present in smoke environment" >&2; exit 1; }
    cd /work/project
    bash build.sh
    test -s dist/index.html
  '

printf 'Offline release smoke test passed for %s (%s)\n' "$VERSION" "$image_platform"
