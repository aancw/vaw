package builder

import (
	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func setup(t *testing.T) (config.Config, string) {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := config.Defaults()
	c.Content.Directory = filepath.Join(d, "vault")
	c.Output.Directory = filepath.Join(d, "dist")
	if e := os.MkdirAll(c.Content.Directory, 0755); e != nil {
		t.Fatal(e)
	}
	return c, d
}
func note(t *testing.T, c config.Config, name, text string) {
	t.Helper()
	if e := os.WriteFile(filepath.Join(c.Content.Directory, name), []byte(text), 0644); e != nil {
		t.Fatal(e)
	}
}
func TestUnpublishRemovesStaleAndFailurePreservesOutput(t *testing.T) {
	c, _ := setup(t)
	c.Publishing.Strict = true
	note(t, c, "index.md", "---\npublish: true\n---\n# Welcome\n")
	note(t, c, "Other.md", "---\npublish: true\n---\nPUBLIC-THEN-PRIVATE-SENTINEL\n")
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	note(t, c, "Other.md", "---\npublish: false\n---\nPUBLIC-THEN-PRIVATE-SENTINEL\n")
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	e := filepath.WalkDir(c.Output.Directory, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			b, e := os.ReadFile(p)
			if e != nil {
				return e
			}
			if strings.Contains(string(b), "PUBLIC-THEN-PRIVATE-SENTINEL") {
				t.Errorf("leak in %s", p)
			}
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	before, e := os.ReadFile(filepath.Join(c.Output.Directory, "index.html"))
	if e != nil {
		t.Fatal(e)
	}
	note(t, c, "index.md", "---\npublish: true\n---\n[[missing]]\n")
	if _, e = Build(c); e == nil {
		t.Fatal("strict build should fail")
	}
	after, e := os.ReadFile(filepath.Join(c.Output.Directory, "index.html"))
	if e != nil || string(before) != string(after) {
		t.Fatalf("previous output changed: %v", e)
	}
}

func TestStrictBuildContinuesWithUnresolvedImageWarning(t *testing.T) {
	c, _ := setup(t)
	c.Publishing.Mode = "implicit"
	c.Publishing.Strict = true
	note(t, c, "index.md", "# Notes\n\n![Missing image](missing.png)\n")
	result, err := Build(c)
	if err != nil {
		t.Fatalf("strict build failed on an image warning: %v", err)
	}
	if result == nil || len(result.Site.Diagnostics) != 1 || result.Site.Diagnostics[0].Severity != content.SeverityWarning {
		t.Fatalf("expected one image warning, got %+v", result)
	}
	if _, err := os.Stat(filepath.Join(c.Output.Directory, "index.html")); err != nil {
		t.Fatalf("build output missing: %v", err)
	}
}

func TestBuildResolvesDynamicSearchPathPerNote(t *testing.T) {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(d, "vaw.yaml")
	if err := os.WriteFile(configPath, []byte("site:\n  title: Search path\ncontent:\n  directory: content\noutput:\n  directory: dist\nassets:\n  search_paths: [\"missing\", \"assets\"]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(d, "content", "note-folder", "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "content", "note-folder", "note.md"), []byte("---\npublish: true\n---\n![[Paste image.png]]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "content", "note-folder", "assets", "Paste image.png"), []byte("NOTE_IMAGE_BYTES"), 0644); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(configPath, true)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Build(c)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Site.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", result.Site.Diagnostics)
	}
	data, err := os.ReadFile(filepath.Join(d, "dist", "assets", "media", "note-folder", "assets", "Paste image.png"))
	if err != nil || string(data) != "NOTE_IMAGE_BYTES" {
		t.Fatalf("published note asset = %q, %v", data, err)
	}
	cached, err := Build(c)
	if err != nil || !cached.CacheHit {
		t.Fatalf("second build cache hit = %v, %v", cached, err)
	}
}

func TestBuildRespectsStaticAndDynamicAssetToggles(t *testing.T) {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(d, "vaw.yaml")
	if err := os.WriteFile(configPath, []byte("site:\n  title: Asset modes\ncontent:\n  directory: content\noutput:\n  directory: dist\nassets:\n  dynamic: false\n  search_paths: [\"assets\"]\n  static: true\n  static_paths: [\"shared-assets\"]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(d, "content", "note-folder", "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(d, "content", "shared-assets"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "content", "note-folder", "note.md"), []byte("---\npublish: true\n---\n![[Paste image.png]]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "content", "note-folder", "assets", "Paste image.png"), []byte("DYNAMIC_IMAGE_BYTES"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "content", "shared-assets", "Paste image.png"), []byte("STATIC_IMAGE_BYTES"), 0644); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(configPath, true)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Build(c)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Site.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", result.Site.Diagnostics)
	}
	data, err := os.ReadFile(filepath.Join(d, "dist", "assets", "media", "shared-assets", "Paste image.png"))
	if err != nil || string(data) != "STATIC_IMAGE_BYTES" {
		t.Fatalf("published static asset = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(d, "dist", "assets", "media", "note-folder", "assets", "Paste image.png")); !os.IsNotExist(err) {
		t.Fatalf("disabled dynamic asset was published: %v", err)
	}
}
func TestOutputSafety(t *testing.T) {
	c, d := setup(t)
	note(t, c, "index.md", "---\npublish: true\n---\n# Notes\n")
	for _, out := range []string{c.Content.Directory, filepath.Join(c.Content.Directory, "dist"), d, string(filepath.Separator)} {
		c.Output.Directory = out
		if _, e := Build(c); e == nil {
			t.Fatalf("accepted dangerous output %s", out)
		}
	}
	c.Output.Directory = filepath.Join(d, "unowned")
	if e := os.MkdirAll(c.Output.Directory, 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(c.Output.Directory, "important"), []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := Build(c); e == nil {
		t.Fatal("replaced unowned output")
	}
	link := filepath.Join(d, "link")
	if e := os.Symlink(c.Content.Directory, link); e != nil {
		t.Skip(e)
	}
	c.Output.Directory = filepath.Join(link, "dist")
	if _, e := Build(c); e == nil {
		t.Fatal("accepted symlink")
	}
}

func TestPrivacyAcrossCompleteOutput(t *testing.T) {
	c, _ := setup(t)
	c.Publishing.Strict = false
	note(t, c, "index.md", "---\npublish: true\n---\n# [PRIVATE-LABEL-SENTINEL](Secret.md)\n\n[[Secret|PRIVATE-WIKI-SENTINEL]]\n\n[PRIVATE-ROOT-SENTINEL](/Secret.md)\n\n![[Secret]]\n\n%%COMMENT-BODY-SENTINEL%%\n")
	note(t, c, "Secret.md", "---\npublish: false\ntitle: PRIVATE-TITLE-SENTINEL\n---\nPRIVATE-BODY-SENTINEL\n")
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	if e := filepath.WalkDir(c.Output.Directory, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		for _, s := range []string{"PRIVATE-LABEL-SENTINEL", "PRIVATE-WIKI-SENTINEL", "PRIVATE-ROOT-SENTINEL", "PRIVATE-TITLE-SENTINEL", "PRIVATE-BODY-SENTINEL", "COMMENT-BODY-SENTINEL"} {
			if strings.Contains(strings.ToLower(string(b)), strings.ToLower(s)) {
				t.Errorf("%s leaked into %s", s, p)
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestDeterministicBuild(t *testing.T) {
	c, _ := setup(t)
	note(t, c, "index.md", "---\npublish: true\n---\n# Notes\n\n[[Other]]\n")
	note(t, c, "Other.md", "---\npublish: true\n---\n# Other\n")
	read := func() map[string]string {
		files := map[string]string{}
		e := filepath.WalkDir(c.Output.Directory, func(p string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if !d.IsDir() {
				b, e := os.ReadFile(p)
				if e != nil {
					return e
				}
				r, _ := filepath.Rel(c.Output.Directory, p)
				files[r] = string(b)
			}
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
		return files
	}
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	before := read()
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	after := read()
	if len(before) != len(after) {
		t.Fatal("file count changed")
	}
	for p, b := range before {
		if after[p] != b {
			t.Errorf("non-deterministic %s", p)
		}
	}
}

func TestStaticHTTPUnicodeAndSubpath(t *testing.T) {
	c, _ := setup(t)
	c.Site.BaseURL = "https://example.test/notes/"
	note(t, c, "index.md", "---\npublish: true\n---\n# Start\n\n[[Résumé]]\n")
	note(t, c, "Résumé.md", "---\npublish: true\n---\n# Résumé\n\n[[index]]\n")
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	h := http.StripPrefix("/notes", http.FileServer(http.Dir(c.Output.Directory)))
	for _, route := range []string{"/notes/", "/notes/r%C3%A9sum%C3%A9/"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://example.test"+route, nil))
		if w.Code != 200 {
			t.Fatalf("%s returned %d", route, w.Code)
		}
		for _, match := range regexp.MustCompile(`(?:href|src)="([^"]+)"`).FindAllStringSubmatch(w.Body.String(), -1) {
			u := match[1]
			if !strings.HasPrefix(u, "/notes/") {
				continue
			}
			parsed, e := url.Parse(u)
			if e != nil {
				t.Fatal(e)
			}
			parsed.Fragment = ""
			u = parsed.String()
			r := httptest.NewRecorder()
			h.ServeHTTP(r, httptest.NewRequest("GET", "http://example.test"+u, nil))
			if r.Code != 200 {
				t.Errorf("%s links to %s: %d", route, u, r.Code)
			}
		}
	}
}
