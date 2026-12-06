// Package release reads, resolves, and writes explicit vaw release pins.
package release

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const SchemaVersion = 1

var (
	repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	versionPattern    = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?$`)
	checksumPattern   = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

func validChecksum(value string) bool {
	if !checksumPattern.MatchString(value) {
		return false
	}
	for i := 1; i < len(value); i++ {
		if value[i] != value[0] {
			return true
		}
	}
	return false
}

// supportedPlatforms lists the release targets supported by the official packager.
var supportedPlatforms = [...]string{
	"darwin-amd64",
	"darwin-arm64",
	"linux-amd64",
	"linux-arm64",
	"windows-amd64",
	"windows-arm64",
}

// SupportedPlatforms returns the platform targets supported by official releases.
func SupportedPlatforms() []string { return append([]string(nil), supportedPlatforms[:]...) }

// Artifact is one platform-specific executable included in a release lock.
type Artifact struct {
	Platform string
	Filename string
	SHA256   string
}

// Lock pins a vaw release and all official cross-platform artifacts.
type Lock struct {
	SchemaVersion int
	Repository    string
	Version       string
	Artifacts     []Artifact
}

// Filename returns the canonical executable name for a supported platform.
func Filename(platform string) (string, error) {
	if !isPlatform(platform) {
		return "", fmt.Errorf("unsupported release platform %q", platform)
	}
	name := "vaw-" + platform
	if strings.HasPrefix(platform, "windows-") {
		name += ".exe"
	}
	return name, nil
}

// CurrentPlatform returns the lock platform name for the current Go target.
func CurrentPlatform(goos, goarch string) (string, error) {
	platform := goos + "-" + goarch
	if !isPlatform(platform) {
		return "", fmt.Errorf("unsupported platform %s/%s; supported targets: %s", goos, goarch, strings.Join(supportedPlatforms[:], ", "))
	}
	return platform, nil
}

func isPlatform(platform string) bool {
	for _, candidate := range supportedPlatforms {
		if candidate == platform {
			return true
		}
	}
	return false
}

// Validate rejects incomplete pins, placeholders, unsafe names, and missing targets.
func (l *Lock) Validate() error {
	if l == nil {
		return errors.New("vaw.lock is empty")
	}
	if l.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported vaw.lock schema version %d (supported: %d)", l.SchemaVersion, SchemaVersion)
	}
	if !repositoryPattern.MatchString(l.Repository) || strings.Contains(l.Repository, "..") {
		return fmt.Errorf("invalid repository %q; expected OWNER/REPOSITORY", l.Repository)
	}
	if !versionPattern.MatchString(l.Version) {
		return fmt.Errorf("invalid pinned version %q; expected a release tag such as v1.2.3", l.Version)
	}
	if len(l.Artifacts) != len(supportedPlatforms) {
		return fmt.Errorf("vaw.lock must contain exactly %d platform artifacts", len(supportedPlatforms))
	}
	seen := make(map[string]bool, len(l.Artifacts))
	for _, artifact := range l.Artifacts {
		if !isPlatform(artifact.Platform) {
			return fmt.Errorf("unsupported artifact platform %q", artifact.Platform)
		}
		if seen[artifact.Platform] {
			return fmt.Errorf("duplicate artifact platform %q", artifact.Platform)
		}
		seen[artifact.Platform] = true
		filename, _ := Filename(artifact.Platform)
		if artifact.Filename != filename {
			return fmt.Errorf("artifact %s must use filename %q", artifact.Platform, filename)
		}
		if !validChecksum(artifact.SHA256) {
			return fmt.Errorf("artifact %s has an invalid SHA-256 checksum", artifact.Platform)
		}
	}
	return nil
}

// ReadLock parses a strict, shell-readable key/value lock without evaluating it.
// The format is line-oriented and never sourced by the bootstrap script.
func ReadLock(path string) (*Lock, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("read vaw.lock: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("vaw.lock must be a regular file, not a symlink")
	}
	if info.Size() > 64*1024 {
		return nil, errors.New("vaw.lock exceeds the 64 KiB size limit")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read vaw.lock: %w", err)
	}
	l, err := parseLock(b)
	if err != nil {
		return nil, fmt.Errorf("invalid vaw.lock: %w", err)
	}
	return l, nil
}

func parseLock(data []byte) (*Lock, error) {
	l := &Lock{}
	seenKeys := make(map[string]bool)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 1024), 4096)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || key == "" || strings.Contains(value, "=") {
			return nil, fmt.Errorf("line %d must contain one key=value pair", lineNo)
		}
		if seenKeys[key] {
			return nil, fmt.Errorf("line %d repeats key %q", lineNo, key)
		}
		seenKeys[key] = true
		switch {
		case key == "schema_version":
			if value != "1" {
				return nil, fmt.Errorf("line %d has unsupported schema_version %q", lineNo, value)
			}
			l.SchemaVersion = SchemaVersion
		case key == "repository":
			l.Repository = value
		case key == "version":
			l.Version = value
		case strings.HasPrefix(key, "artifact."):
			platform := strings.TrimPrefix(key, "artifact.")
			filename, hash, hasPair := strings.Cut(value, ":")
			if !hasPair || strings.Contains(hash, ":") {
				return nil, fmt.Errorf("line %d artifact must be FILENAME:SHA256", lineNo)
			}
			l.Artifacts = append(l.Artifacts, Artifact{Platform: platform, Filename: filename, SHA256: hash})
		default:
			return nil, fmt.Errorf("line %d has unknown key %q", lineNo, key)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read lock lines: %w", err)
	}
	for _, required := range []string{"schema_version", "repository", "version"} {
		if !seenKeys[required] {
			return nil, fmt.Errorf("missing %s", required)
		}
	}
	sort.Slice(l.Artifacts, func(i, j int) bool { return l.Artifacts[i].Platform < l.Artifacts[j].Platform })
	return l, l.Validate()
}

// WriteLock validates the pin and atomically replaces path with a regular file.
func WriteLock(path string, l *Lock) error {
	if err := l.Validate(); err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("refusing to replace a non-regular vaw.lock")
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect vaw.lock: %w", err)
	}
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return fmt.Errorf("create lock directory: %w", err)
	}
	temp, err := os.CreateTemp(parent, ".vaw.lock-*")
	if err != nil {
		return fmt.Errorf("create temporary lock: %w", err)
	}
	name := temp.Name()
	defer os.Remove(name)
	if err := temp.Chmod(0644); err != nil {
		temp.Close()
		return fmt.Errorf("set lock permissions: %w", err)
	}
	if _, err := io.WriteString(temp, formatLock(l)); err != nil {
		temp.Close()
		return fmt.Errorf("write lock: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync lock: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close lock: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("replace vaw.lock: %w", err)
	}
	return nil
}

func formatLock(l *Lock) string {
	artifacts := append([]Artifact(nil), l.Artifacts...)
	sort.Slice(artifacts, func(i, j int) bool { return artifacts[i].Platform < artifacts[j].Platform })
	var b strings.Builder
	fmt.Fprintf(&b, "schema_version=%d\nrepository=%s\nversion=%s\n", l.SchemaVersion, l.Repository, l.Version)
	for _, artifact := range artifacts {
		fmt.Fprintf(&b, "artifact.%s=%s:%s\n", artifact.Platform, artifact.Filename, artifact.SHA256)
	}
	return b.String()
}

const (
	githubAPIBase    = "https://api.github.com"
	githubAPIVersion = "2026-03-10"
	githubBase       = "https://github.com"
	manifestFilename = "release-manifest.json"
	licenseFilename  = "LICENSE"
	dependenciesFile = "dependencies.txt"
	noticesFilename  = "THIRD_PARTY_NOTICES.txt"
)

// Resolve reads an exact, non-draft GitHub release and verifies its published
// checksum manifest before returning a complete lock. It never selects latest.
func Resolve(ctx context.Context, repository, version string) (*Lock, error) {
	return resolve(ctx, repository, version, &http.Client{Timeout: 30 * time.Second}, githubAPIBase, githubBase)
}

func resolve(ctx context.Context, repository, version string, client *http.Client, apiBase, releaseBase string) (*Lock, error) {
	if !repositoryPattern.MatchString(repository) || strings.Contains(repository, "..") {
		return nil, fmt.Errorf("invalid repository %q; expected OWNER/REPOSITORY", repository)
	}
	if !versionPattern.MatchString(version) {
		return nil, fmt.Errorf("invalid release version %q; expected a tag such as v1.2.3", version)
	}
	repoParts := strings.Split(repository, "/")
	apiURL := strings.TrimSuffix(apiBase, "/") + "/repos/" + url.PathEscape(repoParts[0]) + "/" + url.PathEscape(repoParts[1]) + "/releases/tags/" + url.PathEscape(version)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create GitHub release request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch release %s: %w", version, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release %s was unavailable (GitHub returned HTTP %d)", version, resp.StatusCode)
	}
	var metadata struct {
		TagName    string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1024*1024)).Decode(&metadata); err != nil {
		return nil, fmt.Errorf("decode release metadata: %w", err)
	}
	if metadata.TagName != version || metadata.Draft || metadata.Prerelease {
		return nil, fmt.Errorf("release metadata does not describe a published stable tag %q", version)
	}
	assetSet := make(map[string]bool, len(metadata.Assets))
	for _, asset := range metadata.Assets {
		assetSet[asset.Name] = true
	}
	if !assetSet["checksums.txt"] {
		return nil, errors.New("release is missing checksums.txt")
	}
	for _, required := range []string{manifestFilename, licenseFilename, dependenciesFile, noticesFilename} {
		if !assetSet[required] {
			return nil, fmt.Errorf("release is missing required asset %s", required)
		}
	}
	for _, platform := range supportedPlatforms {
		filename, _ := Filename(platform)
		if !assetSet[filename] {
			return nil, fmt.Errorf("release is missing required artifact %s", filename)
		}
	}
	checksumData, err := fetchReleaseAsset(ctx, client, releaseBase, repository, version, "checksums.txt", 64*1024)
	if err != nil {
		return nil, fmt.Errorf("fetch release checksums: %w", err)
	}
	manifest, err := parseChecksums(bytes.NewReader(checksumData))
	if err != nil {
		return nil, err
	}
	lock := &Lock{SchemaVersion: SchemaVersion, Repository: repository, Version: version}
	for _, platform := range supportedPlatforms {
		filename, _ := Filename(platform)
		hash, exists := manifest[filename]
		if !exists {
			return nil, fmt.Errorf("checksums.txt is missing %s", filename)
		}
		lock.Artifacts = append(lock.Artifacts, Artifact{Platform: platform, Filename: filename, SHA256: hash})
	}
	if err := lock.Validate(); err != nil {
		return nil, err
	}
	for _, filename := range []string{manifestFilename, licenseFilename, dependenciesFile, noticesFilename} {
		if !validChecksum(manifest[filename]) {
			return nil, fmt.Errorf("checksums.txt is missing a valid checksum for %s", filename)
		}
	}
	manifestData, err := fetchReleaseAsset(ctx, client, releaseBase, repository, version, manifestFilename, 1024*1024)
	if err != nil {
		return nil, fmt.Errorf("fetch release manifest: %w", err)
	}
	if Hash(manifestData) != manifest[manifestFilename] {
		return nil, errors.New("release-manifest.json checksum does not match checksums.txt")
	}
	if err := validateReleaseManifest(manifestData, lock, manifest); err != nil {
		return nil, err
	}
	return lock, nil
}

func fetchReleaseAsset(ctx context.Context, client *http.Client, base, repository, version, filename string, maxSize int64) ([]byte, error) {
	assetURL := strings.TrimSuffix(base, "/") + "/" + repository + "/releases/download/" + url.PathEscape(version) + "/" + filename
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxSize {
		return nil, fmt.Errorf("asset %s exceeds the %d-byte size limit", filename, maxSize)
	}
	return data, nil
}

func validateReleaseManifest(data []byte, lock *Lock, checksums map[string]string) error {
	var manifest struct {
		SchemaVersion int    `json:"schema_version"`
		Repository    string `json:"repository"`
		Version       string `json:"version"`
		Artifacts     []struct {
			Platform string `json:"platform"`
			Filename string `json:"filename"`
			SHA256   string `json:"sha256"`
		} `json:"artifacts"`
		License struct {
			Filename string `json:"filename"`
			SHA256   string `json:"sha256"`
		} `json:"license"`
		Dependencies struct {
			Filename string `json:"filename"`
			SHA256   string `json:"sha256"`
		} `json:"dependencies"`
		ThirdPartyNotices struct {
			Filename string `json:"filename"`
			SHA256   string `json:"sha256"`
		} `json:"third_party_notices"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("invalid release-manifest.json: %w", err)
	}
	if manifest.SchemaVersion != SchemaVersion || !strings.EqualFold(manifest.Repository, lock.Repository) || manifest.Version != lock.Version {
		return errors.New("release manifest does not match the requested repository, version, or schema")
	}
	if len(manifest.Artifacts) != len(lock.Artifacts) {
		return errors.New("release manifest must list every supported platform exactly once")
	}
	listed := make(map[string]bool, len(manifest.Artifacts))
	for _, artifact := range manifest.Artifacts {
		if listed[artifact.Platform] {
			return fmt.Errorf("release manifest repeats platform %q", artifact.Platform)
		}
		listed[artifact.Platform] = true
		filename, err := Filename(artifact.Platform)
		if err != nil || filename != artifact.Filename || artifact.SHA256 != checksums[filename] {
			return fmt.Errorf("release manifest artifact %q does not match checksums.txt", artifact.Platform)
		}
	}
	if manifest.License.Filename != licenseFilename || manifest.License.SHA256 != checksums[licenseFilename] {
		return errors.New("release manifest LICENSE checksum does not match checksums.txt")
	}
	if manifest.Dependencies.Filename != dependenciesFile || manifest.Dependencies.SHA256 != checksums[dependenciesFile] {
		return errors.New("release manifest dependencies.txt checksum does not match checksums.txt")
	}
	if manifest.ThirdPartyNotices.Filename != noticesFilename || manifest.ThirdPartyNotices.SHA256 != checksums[noticesFilename] {
		return errors.New("release manifest THIRD_PARTY_NOTICES.txt checksum does not match checksums.txt")
	}
	return nil
}

func parseChecksums(r io.Reader) (map[string]string, error) {
	result := make(map[string]string, len(supportedPlatforms))
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1024), 4096)
	for lineNo := 1; scanner.Scan(); lineNo++ {
		line := scanner.Text()
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 || !validChecksum(fields[0]) {
			return nil, fmt.Errorf("checksums.txt line %d must be SHA256  FILENAME", lineNo)
		}
		filename := strings.TrimPrefix(fields[1], "*")
		if filepath.Base(filename) != filename || strings.ContainsAny(filename, `/\`) {
			return nil, fmt.Errorf("checksums.txt line %d contains an unsafe filename", lineNo)
		}
		if _, duplicate := result[filename]; duplicate {
			return nil, fmt.Errorf("checksums.txt repeats %s", filename)
		}
		result[filename] = fields[0]
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read checksums.txt: %w", err)
	}
	return result, nil
}

// Upgrade resolves the requested release and atomically replaces only lockPath.
func Upgrade(ctx context.Context, lockPath, repository, version string) error {
	lock, err := Resolve(ctx, repository, version)
	if err != nil {
		return err
	}
	if err := WriteLock(lockPath, lock); err != nil {
		return fmt.Errorf("write upgraded vaw.lock: %w", err)
	}
	return nil
}

// Hash computes the SHA-256 digest used in release locks and manifests.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
