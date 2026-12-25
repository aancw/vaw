package builder

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

// The cache never supplies HTML for a new build: it only skips an unchanged,
// complete output after verifying hashes of both inputs and output files.
type buildManifest struct {
	Schema        int
	Input, Output string
	Site          *content.Site
}

// Captured once for this running process, so replacing an executable on disk
// cannot make an old preview process reuse a newer generator's cache identity.
var generatorIdentity = func() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	h := sha256.New()
	if hashFile(h, p) != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}()

func cacheDir(c config.Config, out string) (string, error) {
	cache, e := canonical(c.Build.CacheDirectory)
	if e != nil {
		return "", e
	}
	src, e := canonical(c.Content.Directory)
	if e != nil {
		return "", e
	}
	if within(src, cache) || within(out, cache) || within(cache, out) || within(cache, src) {
		return "", fmt.Errorf("cache directory overlaps source or output")
	}
	return cache, nil
}

func cachePath(c config.Config, out string) string {
	if !c.Build.Incremental {
		return ""
	}
	cache, e := cacheDir(c, out)
	if e != nil {
		return ""
	}
	key := sha256.Sum256([]byte(out))
	return filepath.Join(cache, hex.EncodeToString(key[:])+".json")
}
func inputHash(c config.Config) (string, error) {
	h := sha256.New()
	data, e := json.Marshal(c)
	if e != nil {
		return "", e
	}
	h.Write([]byte("vaw-build-cache-2\x00"))
	h.Write(data)
	if generatorIdentity == "" {
		return "", fmt.Errorf("generator identity unavailable")
	}
	h.Write([]byte(generatorIdentity))
	roots := []string{c.Content.Directory}
	if c.Theme.Directory != "" {
		roots = append(roots, c.Theme.Directory)
	}
	count := 0
	var size int64
	for i, root := range roots {
		fmt.Fprintf(h, "\x00root:%d:%d:%s\x00", i, len(root), root)
		if e = filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if p != root && strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			info, e := d.Info()
			if e != nil {
				return e
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			count++
			size += info.Size()
			if count > 200000 || size > 2<<30 {
				return fmt.Errorf("cache input limit exceeded")
			}
			rel, _ := filepath.Rel(root, p)
			fmt.Fprintf(h, "\x00%s\x00%d\x00", filepath.ToSlash(rel), info.Size())
			return hashFile(h, p)
		}); e != nil {
			return "", e
		}
	}
	if c.Theme.CustomCSS != "" {
		if e = hashAuxiliary(h, c.Theme.CustomCSS); e != nil {
			return "", e
		}
	}
	if c.Site.Favicon != "" && !strings.HasPrefix(c.Site.Favicon, "https://") && !strings.HasPrefix(c.Site.Favicon, "http://") {
		if e = hashAuxiliary(h, c.Site.Favicon); e != nil {
			return "", e
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashAuxiliary(w io.Writer, p string) error {
	info, e := os.Stat(p)
	if e != nil {
		return e
	}
	fmt.Fprintf(w, "\x00aux:%d:%s:%d\x00", len(p), p, info.Size())
	return hashFile(w, p)
}
func hashFile(w io.Writer, p string) error {
	f, e := os.Open(p)
	if e != nil {
		return e
	}
	defer f.Close()
	_, e = io.Copy(w, f)
	return e
}
func outputHash(dir string) (string, error) {
	h := sha256.New()
	e := filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in output")
		}
		if d.IsDir() {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("non-regular output")
		}
		r, _ := filepath.Rel(dir, p)
		fmt.Fprintf(h, "\x00%s\x00%d\x00", filepath.ToSlash(r), info.Size())
		return hashFile(h, p)
	})
	if e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func readCached(path, input, out string) *content.Site {
	if path == "" || input == "" {
		return nil
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() {
		return nil
	}
	f, e := os.Open(path)
	if e != nil {
		return nil
	}
	defer f.Close()
	var m buildManifest
	if e = json.NewDecoder(io.LimitReader(f, 64<<20)).Decode(&m); e != nil || m.Schema != 2 || m.Input != input || m.Site == nil {
		return nil
	}
	digest, e := outputHash(out)
	if e != nil || digest != m.Output {
		return nil
	}
	return m.Site
}
func writeCached(path, input, out string, site *content.Site) {
	if path == "" || input == "" {
		return
	}
	digest, e := outputHash(out)
	if e != nil {
		return
	}
	summary := *site
	summary.Notes = make([]*content.Note, len(site.Notes))
	estimated := 0
	for i, n := range site.Notes {
		if n == nil {
			continue
		}
		copy := *n
		copy.HTML = ""
		copy.Text = ""
		summary.Notes[i] = &copy
		estimated += 256 + len(n.Title) + len(n.Description) + len(n.RelativePath) + len(n.URL) + len(n.Slug) + len(n.Created) + len(n.Updated)
		for _, v := range n.Aliases {
			estimated += len(v) + 4
		}
		for _, v := range n.Tags {
			estimated += len(v) + 4
		}
		for _, v := range n.Headings {
			estimated += 64 + len(v.Text) + len(v.ID)
		}
		for _, links := range [][]content.Link{n.Links, n.Backlinks} {
			for _, v := range links {
				estimated += 128 + len(v.Target) + len(v.URL) + len(v.Label) + len(v.Context) + len(v.Heading) + len(v.Kind)
			}
		}
		if estimated > 64<<20 {
			return
		}
	}
	data, e := json.Marshal(buildManifest{Schema: 2, Input: input, Output: digest, Site: &summary})
	if e != nil || len(data) > 64<<20 {
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".manifest-")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e != nil {
		f.Close()
		return
	}
	if e = f.Close(); e != nil {
		return
	}
	_ = os.Rename(f.Name(), path)
}
