// Package builder stages complete builds before replacing generator-owned output.
package builder

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
	"github.com/aancw/vaw/internal/renderer"
)

const marker = ".vaw-output"

// pageCachePath returns the page manifest location for a build, or "" when
// incremental rendering is disabled or the cache directory is unsafe.
func pageCachePath(c config.Config, out string) string {
	if !c.Build.Incremental {
		return ""
	}
	dir, err := cacheDir(c, out)
	if err != nil {
		return ""
	}
	key := sha256.Sum256([]byte(out))
	return filepath.Join(dir, hex.EncodeToString(key[:])+".pages.json")
}

type Result struct {
	Site       *content.Site `json:"site"`
	Duration   time.Duration `json:"duration_ns"`
	Output     string        `json:"output"`
	CacheHit   bool          `json:"cache_hit"`
	PageHits   int           `json:"page_hits"`
	PageMisses int           `json:"page_misses"`
}

func Analyze(c config.Config) (*content.Site, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if _, err := safeOutput(c.Output.Directory, c.Content.Directory); err != nil {
		return nil, err
	}
	var dynamicPaths, staticPaths []string
	if c.Assets.Dynamic {
		dynamicPaths = c.Assets.SearchPaths
	}
	if c.Assets.Static {
		staticPaths = c.Assets.StaticPaths
	}
	return content.Load(content.Options{Vault: c.Content.Directory, BasePath: c.BasePath(), Mode: c.Publishing.Mode, FrontmatterKey: c.Publishing.FrontmatterKey, Include: c.Content.Include, Exclude: c.Content.Exclude, MaxFileBytes: 16 << 20, MaxTransclusionDepth: c.Markdown.MaxTransclusionDepth, MaxExpandedBytes: int64(c.Markdown.MaxExpandedBytes), DisableTransclusion: !c.Markdown.Transclusion, Concurrency: c.Build.Concurrency, AssetPolicy: c.Assets.Policy, AssetAllowlist: c.Assets.Allowlist, AssetSearchPaths: dynamicPaths, StaticAssetSearchPaths: staticPaths, FollowSymlinks: c.Assets.FollowSymlinks, ExternalDownloads: c.Assets.ExternalDownloads})
}
func Build(c config.Config) (*Result, error) {
	start := time.Now()
	if err := c.Validate(); err != nil {
		return nil, err
	}
	out, err := safeOutput(c.Output.Directory, c.Content.Directory)
	if err != nil {
		return nil, err
	}
	unlock, err := acquireBuildLock(out)
	if err != nil {
		return nil, err
	}
	defer unlock()
	cache := cachePath(c, out)
	input := ""
	if cache != "" {
		input, _ = inputHash(c)
		if cached := readCached(cache, input, out); cached != nil {
			return &Result{Site: cached, Output: out, CacheHit: true, Duration: time.Since(start)}, nil
		}
	}
	site, err := Analyze(c)
	if err != nil {
		return nil, err
	}
	result := &Result{Site: site, Output: out}
	if c.Publishing.Strict {
		errors := 0
		for _, diagnostic := range site.Diagnostics {
			if diagnostic.IsError() {
				errors++
			}
		}
		if errors > 0 {
			return result, fmt.Errorf("strict build rejected %d error(s); run vaw check for details", errors)
		}
	}
	if err = os.MkdirAll(filepath.Dir(out), 0755); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(filepath.Dir(out), ".vaw-stage-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	renderConfig, err := prepareBranding(stage, c)
	if err != nil {
		return nil, err
	}
	var stats renderer.RenderStats
	if err = renderer.RenderWithOptions(stage, renderConfig, site, renderer.RenderOptions{
		CachePath:      pageCachePath(c, out),
		PreviousOutput: out,
		Stats:          &stats,
	}); err != nil {
		return nil, err
	}
	result.PageHits, result.PageMisses = stats.PageHits, stats.PageMisses
	if err = writeMetadata(stage, c, site); err != nil {
		return nil, err
	}
	// Compatible hosts consume this file; other hosts need equivalent headers.
	headers := "/*\n  X-Content-Type-Options: nosniff\n  Referrer-Policy: strict-origin-when-cross-origin\n  Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' https: http:; media-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'\n"
	if c.Preview && !c.Deployment.PreviewIndexing {
		headers += "  X-Robots-Tag: noindex, nofollow\n"
	}
	if err = os.WriteFile(filepath.Join(stage, "_headers"), []byte(headers), 0644); err != nil {
		return nil, err
	}
	assetPaths := make(map[string]bool, len(site.Assets))
	assetRoot, err := os.OpenRoot(c.Content.Directory)
	if err != nil {
		return nil, err
	}
	defer assetRoot.Close()
	for _, a := range site.Assets {
		// The resolver supplies only regular files; validate the path once more at the write boundary.
		dest := filepath.Join(stage, filepath.FromSlash(a.OutputPath))
		if !within(stage, dest) || filepath.IsAbs(a.OutputPath) {
			return nil, fmt.Errorf("unsafe asset output path")
		}
		key := strings.ToLower(filepath.Clean(a.OutputPath))
		if assetPaths[key] {
			return nil, fmt.Errorf("case-insensitive attachment output collision")
		}
		assetPaths[key] = true
		file, e := a.Open(assetRoot)
		if e != nil {
			return nil, e
		}
		before, e := file.Stat()
		if e != nil {
			file.Close()
			return nil, e
		}
		data, e := io.ReadAll(io.LimitReader(file, (32<<20)+1))
		after, statErr := file.Stat()
		closeErr := file.Close()
		if e != nil {
			return nil, e
		}
		if statErr != nil {
			return nil, statErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if len(data) > 32<<20 {
			return nil, fmt.Errorf("attachment exceeds 32 MiB limit")
		}
		if before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
			return nil, fmt.Errorf("attachment changed while being copied")
		}
		if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
			return nil, e
		}
		if e = os.WriteFile(dest, data, 0644); e != nil {
			return nil, e
		}
	}
	if err = os.WriteFile(filepath.Join(stage, marker), []byte("vaw output schema 1\n"), 0644); err != nil {
		return nil, err
	}
	// Recheck after rendering in case another process changed the destination.
	if _, err = safeOutput(out, c.Content.Directory); err != nil {
		return nil, err
	}
	backup := ""
	if _, e := os.Stat(out); e == nil {
		backup, err = os.MkdirTemp(filepath.Dir(out), ".vaw-previous-")
		if err != nil {
			return nil, err
		}
		if err = os.Remove(backup); err != nil {
			return nil, err
		}
		if err = os.Rename(out, backup); err != nil {
			return nil, err
		}
	}
	if err = os.Rename(stage, out); err != nil {
		if backup != "" {
			if restoreErr := os.Rename(backup, out); restoreErr != nil {
				return nil, errors.Join(err, fmt.Errorf("restore previous output: %w", restoreErr))
			}
		}
		return nil, err
	}
	if backup != "" {
		if err = os.RemoveAll(backup); err != nil {
			return nil, fmt.Errorf("built output, but previous output cleanup failed: %w", err)
		}
	}
	result.Duration = time.Since(start)
	writeCached(cache, input, out, site)
	return result, nil
}
func within(parent, child string) bool {
	r, e := filepath.Rel(parent, child)
	return e == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}
func canonical(p string) (string, error) {
	abs, e := filepath.Abs(p)
	if e != nil {
		return "", e
	}
	// Resolve existing ancestors, reject any symlink rather than permitting aliases.
	for x := abs; ; x = filepath.Dir(x) {
		info, err := os.Lstat(x)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("symlink paths are not allowed: %s", x)
		}
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(x) == x {
			break
		}
	}
	return filepath.Clean(abs), nil
}
func safeOutput(output, vault string) (string, error) {
	out, err := canonical(output)
	if err != nil {
		return "", err
	}
	src, err := canonical(vault)
	if err != nil {
		return "", err
	}
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	if out == filepath.Dir(out) || out == cwd || out == home || within(out, src) || within(src, out) {
		return "", fmt.Errorf("output must be outside the vault and cannot be a root, home, working directory or vault ancestor")
	}
	info, err := os.Lstat(out)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("output exists and is not a directory")
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return "", err
	}
	if len(entries) > 0 {
		markerPath := filepath.Join(out, marker)
		info, e := os.Lstat(markerPath)
		if e != nil || !info.Mode().IsRegular() {
			return "", fmt.Errorf("output ownership marker must be a regular file")
		}
		data, e := os.ReadFile(markerPath)
		if e != nil || string(data) != "vaw output schema 1\n" {
			return "", fmt.Errorf("refusing to replace non-empty output without a valid %s marker", marker)
		}
	}
	return out, nil
}
