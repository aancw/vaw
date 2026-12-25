package renderer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

// pageCache reuses rendered pages from a previous build. It maps a
// fingerprint of every input a page depends on to the output-relative path
// of the cached file. A hit copies the previous file instead of executing
// the template again. A miss renders the page and records the fingerprint.
//
// The cache never decides on its own what changed. Callers pass a
// fingerprint built from the page data, the navigation tree, the
// configuration and the template source. If any of those change, the
// fingerprint changes and the page is rendered fresh. Only eligible notes
// reach the renderer, so private-note content never enters a fingerprint.
type pageEntry struct {
	Rel  string `json:"rel"`
	Hash string `json:"hash"`
}

type pageCache struct {
	Source  string
	Entries map[string]pageEntry
	Hits    int
	Misses  int
	mu      sync.Mutex
}

// loadPageCache reads a saved manifest. A manifest written for a different
// output directory, or a corrupt one, is ignored: the build renders fresh.
func loadPageCache(path, source string) *pageCache {
	if path == "" {
		return nil
	}
	// A missing or mismatched manifest starts empty. The first build
	// records every page, so later builds can reuse them. Lookups still
	// verify file hashes, so a stale manifest cannot leak wrong content.
	empty := &pageCache{Source: source, Entries: make(map[string]pageEntry)}
	if source == "" {
		return empty
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return empty
	}
	var manifest struct {
		Version int                  `json:"version"`
		Source  string               `json:"source"`
		Entries map[string]pageEntry `json:"entries"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.Version != 1 || manifest.Source != source {
		return empty
	}
	if manifest.Entries == nil {
		manifest.Entries = make(map[string]pageEntry)
	}
	return &pageCache{Source: source, Entries: manifest.Entries}
}

func (c *pageCache) save(path string) {
	if c == nil || path == "" {
		return
	}
	c.mu.Lock()
	entries := make(map[string]pageEntry, len(c.Entries))
	for key, entry := range c.Entries {
		entries[key] = entry
	}
	c.mu.Unlock()
	data, err := json.Marshal(struct {
		Version int                  `json:"version"`
		Source  string               `json:"source"`
		Entries map[string]pageEntry `json:"entries"`
	}{Version: 1, Source: c.Source, Entries: entries})
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pages-")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return
	}
	if err := tmp.Close(); err != nil {
		return
	}
	_ = os.Rename(tmp.Name(), path)
}

// lookup reports whether the previous output still holds the page this key
// describes, and verifies the cached file's hash before any copy.
func (c *pageCache) lookup(key, rel string) bool {
	if c == nil || key == "" || c.Source == "" {
		return false
	}
	c.mu.Lock()
	entry, ok := c.Entries[key]
	c.mu.Unlock()
	if !ok || entry.Rel != rel || entry.Hash == "" {
		return false
	}
	actual, err := hashFileBytes(filepath.Join(c.Source, filepath.FromSlash(rel)))
	if err != nil || actual != entry.Hash {
		return false
	}
	c.mu.Lock()
	c.Hits++
	c.mu.Unlock()
	return true
}

func (c *pageCache) record(key, rel string, data []byte) {
	if c == nil || key == "" {
		return
	}
	sum := sha256.Sum256(data)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Entries == nil {
		c.Entries = make(map[string]pageEntry)
	}
	c.Entries[key] = pageEntry{Rel: rel, Hash: hex.EncodeToString(sum[:])}
}

func hashFileBytes(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// renderPage renders one page into dir, copying a previous output file when
// the fingerprint proves the page is unchanged.
func renderPage(dir, rel string, data pageData, tmpl *template.Template, cache *pageCache, key string) error {
	if cache != nil && cache.lookup(key, rel) {
		if err := copyFile(filepath.Join(cache.Source, filepath.FromSlash(rel)), filepath.Join(dir, filepath.FromSlash(rel))); err == nil {
			return nil
		}
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, filepath.FromSlash(rel)), buf.Bytes()); err != nil {
		return err
	}
	if cache != nil && key != "" {
		cache.mu.Lock()
		cache.Misses++
		cache.mu.Unlock()
		cache.record(key, rel, buf.Bytes())
	}
	return nil
}

func writePreviewCached(output, route string, note *content.Note, cache *pageCache) error {
	key := previewFingerprint(note)
	rel := filepath.Join(filepath.Dir(filepath.FromSlash(route)), "preview.json")
	if cache != nil && cache.lookup(key, filepath.ToSlash(rel)) {
		if err := copyFile(filepath.Join(cache.Source, rel), filepath.Join(output, rel)); err == nil {
			return nil
		}
	}
	if err := writePreview(output, route, note); err != nil {
		return err
	}
	if cache != nil {
		if data, err := os.ReadFile(filepath.Join(output, rel)); err == nil {
			cache.record(key, filepath.ToSlash(rel), data)
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func hashJSON(h hash.Hash, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		_, _ = h.Write([]byte("unhashable"))
		return
	}
	_, _ = h.Write(data)
}

// pageFingerprint hashes the rendered page data, including the navigation
// tree, so any input the template can see invalidates the cached page.
func pageFingerprint(data pageData) string {
	h := sha256.New()
	_, _ = h.Write([]byte("vaw-page-1\x00"))
	hashJSON(h, data)
	return hex.EncodeToString(h.Sum(nil))
}

func previewFingerprint(note *content.Note) string {
	h := sha256.New()
	_, _ = h.Write([]byte("vaw-preview-1\x00"))
	_, _ = h.Write([]byte(displayTitle(note)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(note.Text))
	return hex.EncodeToString(h.Sum(nil))
}

// pageInputs is the salt mixed into every page fingerprint. It covers the
// configuration, the generator binary and the template source, so a change
// to any of them invalidates every cached page at once.
func pageInputs(cfg config.Config) string {
	h := sha256.New()
	data, err := json.Marshal(cfg)
	if err != nil {
		return ""
	}
	_, _ = h.Write(data)
	if id := generatorIdentity(); id != "" {
		_, _ = h.Write([]byte(id))
	}
	if cfg.Theme.Directory != "" {
		if raw, err := os.ReadFile(filepath.Join(cfg.Theme.Directory, "templates", "page.html")); err == nil {
			_, _ = h.Write(raw)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

var generatorID = func() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	h := sha256.New()
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}()

func generatorIdentity() string { return generatorID }

func renderWorkers(cfg config.Config) int {
	n := cfg.Build.Concurrency
	if n <= 0 {
		n = runtime.GOMAXPROCS(0)
	}
	if n < 1 {
		n = 1
	}
	if n > 32 {
		n = 32
	}
	return n
}

// runParallel runs jobs with a bounded worker pool and returns the first
// error by job order, so failures are deterministic regardless of timing.
func runParallel(n int, jobs []func() error) error {
	if n <= 1 || len(jobs) <= 1 {
		for _, job := range jobs {
			if err := job(); err != nil {
				return err
			}
		}
		return nil
	}
	errs := make([]error, len(jobs))
	var wg sync.WaitGroup
	queue := make(chan int)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				errs[i] = jobs[i]()
			}
		}()
	}
	for i := range jobs {
		queue <- i
	}
	close(queue)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
