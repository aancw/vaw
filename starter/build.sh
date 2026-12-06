#!/usr/bin/env bash

set -euo pipefail

fail() {
  printf 'vaw bootstrap: %s\n' "$*" >&2
  exit 1
}

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$SCRIPT_DIR"
LOCK_FILE="$SCRIPT_DIR/vaw.lock"

[[ -f "$LOCK_FILE" && ! -L "$LOCK_FILE" ]] || fail "vaw.lock must be a regular file"

schema_version=""
repository=""
version=""
artifact_darwin_amd64=""
artifact_darwin_arm64=""
artifact_linux_amd64=""
artifact_linux_arm64=""
artifact_windows_amd64=""
artifact_windows_arm64=""
entry_count=0

# Parse the deliberately small lock format as data. Never source/eval the file.
while IFS= read -r line || [[ -n "$line" ]]; do
  line="${line%$'\r'}"
  [[ -z "$line" || "$line" == \#* ]] && continue
  [[ "$line" == *=* ]] || fail "invalid vaw.lock line: expected key=value"
  key="${line%%=*}"
  value="${line#*=}"
  [[ "$value" != *=* ]] || fail "invalid vaw.lock line: expected one equals sign"
  entry_count=$((entry_count + 1))
  case "$key" in
    schema_version)
      [[ -z "$schema_version" ]] || fail "duplicate schema_version in vaw.lock"
      schema_version="$value"
      ;;
    repository)
      [[ -z "$repository" ]] || fail "duplicate repository in vaw.lock"
      repository="$value"
      ;;
    version)
      [[ -z "$version" ]] || fail "duplicate version in vaw.lock"
      version="$value"
      ;;
    artifact.darwin-amd64)
      [[ -z "$artifact_darwin_amd64" ]] || fail "duplicate artifact.darwin-amd64 in vaw.lock"
      artifact_darwin_amd64="$value"
      ;;
    artifact.darwin-arm64)
      [[ -z "$artifact_darwin_arm64" ]] || fail "duplicate artifact.darwin-arm64 in vaw.lock"
      artifact_darwin_arm64="$value"
      ;;
    artifact.linux-amd64)
      [[ -z "$artifact_linux_amd64" ]] || fail "duplicate artifact.linux-amd64 in vaw.lock"
      artifact_linux_amd64="$value"
      ;;
    artifact.linux-arm64)
      [[ -z "$artifact_linux_arm64" ]] || fail "duplicate artifact.linux-arm64 in vaw.lock"
      artifact_linux_arm64="$value"
      ;;
    artifact.windows-amd64)
      [[ -z "$artifact_windows_amd64" ]] || fail "duplicate artifact.windows-amd64 in vaw.lock"
      artifact_windows_amd64="$value"
      ;;
    artifact.windows-arm64)
      [[ -z "$artifact_windows_arm64" ]] || fail "duplicate artifact.windows-arm64 in vaw.lock"
      artifact_windows_arm64="$value"
      ;;
    *) fail "unknown vaw.lock key: $key" ;;
  esac
done < "$LOCK_FILE"

[[ "$entry_count" -eq 9 && "$schema_version" == 1 ]] || fail "vaw.lock is an unconfigured template; pin a published release with 'vaw upgrade --version vX.Y.Z'"
[[ "$repository" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ && "$repository" != *..* ]] || fail "invalid repository in vaw.lock"
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || fail "vaw.lock has no valid pinned version; pin an exact release before building"

validate_artifact() {
  local platform="$1" value="$2" filename="$3" digest first repeated
  [[ "$value" =~ ^([a-z0-9.-]+):([a-f0-9]{64})$ ]] || fail "invalid checksum entry for $platform"
  [[ "${BASH_REMATCH[1]}" == "$filename" ]] || fail "unexpected artifact filename for $platform"
  digest="${BASH_REMATCH[2]}"
  first="${digest:0:1}"
  printf -v repeated '%*s' "${#digest}" ''
  repeated="${repeated// /$first}"
  [[ "$digest" != "$repeated" ]] || fail "placeholder checksum for $platform is invalid"
}

validate_artifact darwin-amd64 "$artifact_darwin_amd64" vaw-darwin-amd64
validate_artifact darwin-arm64 "$artifact_darwin_arm64" vaw-darwin-arm64
validate_artifact linux-amd64 "$artifact_linux_amd64" vaw-linux-amd64
validate_artifact linux-arm64 "$artifact_linux_arm64" vaw-linux-arm64
validate_artifact windows-amd64 "$artifact_windows_amd64" vaw-windows-amd64.exe
validate_artifact windows-arm64 "$artifact_windows_arm64" vaw-windows-arm64.exe

os="$(uname -s)"
arch="$(uname -m)"
case "$os/$arch" in
  Linux/x86_64|Linux/amd64) platform=linux-amd64 ;;
  Linux/aarch64|Linux/arm64) platform=linux-arm64 ;;
  Darwin/x86_64|Darwin/amd64) platform=darwin-amd64 ;;
  Darwin/arm64|Darwin/aarch64) platform=darwin-arm64 ;;
  *) fail "unsupported build host $os/$arch" ;;
esac

case "$platform" in
  linux-amd64) artifact="$artifact_linux_amd64" ;;
  linux-arm64) artifact="$artifact_linux_arm64" ;;
  darwin-amd64) artifact="$artifact_darwin_amd64" ;;
  darwin-arm64) artifact="$artifact_darwin_arm64" ;;
esac
filename="${artifact%%:*}"
expected_sha256="${artifact#*:}"

cache_root="$SCRIPT_DIR/.vaw"
cache_dir="$cache_root/bin/$version"
for path in "$cache_root" "$cache_root/bin" "$cache_dir"; do
  [[ ! -L "$path" ]] || fail "refusing symlinked binary cache path: $path"
done
mkdir -p "$cache_dir"
binary="$cache_dir/$filename"
[[ ! -L "$binary" ]] || fail "refusing symlinked cached generator: $binary"
[[ ! -e "$binary" || -f "$binary" ]] || fail "cached generator path is not a regular file: $binary"

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum < "$1" | { read -r hash _; printf '%s' "$hash"; }
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 < "$1" | { read -r hash _; printf '%s' "$hash"; }
  else
    fail "sha256sum or shasum is required to verify the generator"
  fi
}

verify_binary() {
  local path="$1" actual
  [[ -f "$path" && ! -L "$path" ]] || return 1
  actual="$(sha256_file "$path")" || return 1
  [[ "$actual" == "$expected_sha256" ]]
}

if [[ -f "$binary" ]]; then
  if verify_binary "$binary" && [[ -x "$binary" ]]; then
    printf 'Using verified vaw %s (%s) from cache\n' "$version" "$platform"
  else
    printf 'Cached vaw binary failed checksum or executable validation; downloading a fresh copy\n' >&2
  fi
fi

if ! verify_binary "$binary" || [[ ! -x "$binary" ]]; then
  command -v curl >/dev/null 2>&1 || fail "curl is required to download the pinned generator"
  release_url="https://github.com/$repository/releases/download/$version/$filename"
  temporary="$(mktemp "$cache_dir/.download.XXXXXX")" || fail "could not create a temporary download file"
  trap 'rm -f "$temporary"' EXIT
  if ! curl --fail --silent --show-error --location --retry 3 --connect-timeout 20 --max-time 180 --proto '=https' --tlsv1.2 --output "$temporary" "$release_url"; then
    fail "download failed for pinned release $version ($platform)"
  fi
  if ! verify_binary "$temporary"; then
    fail "checksum verification failed for downloaded $filename; the file was not executed"
  fi
  chmod 0755 "$temporary"
  mv -f "$temporary" "$binary"
  trap - EXIT
fi

verify_binary "$binary" || fail "cached generator failed checksum verification"
"$binary" build
