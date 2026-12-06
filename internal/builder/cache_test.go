package builder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCacheInvalidatesOnSourceOutputAndPolicyChanges(t *testing.T) {
	c, d := setup(t)
	c.Build.CacheDirectory = filepath.Join(d, "cache")
	note(t, c, "index.md", "---\npublish: true\n---\n# Notes\n")
	first, e := Build(c)
	if e != nil {
		t.Fatal(e)
	}
	if first.CacheHit {
		t.Fatal("cold build hit cache")
	}
	second, e := Build(c)
	if e != nil || !second.CacheHit {
		t.Fatalf("unchanged build missed cache: %v", e)
	}
	if e = os.WriteFile(filepath.Join(c.Output.Directory, "index.html"), []byte("tampered"), 0600); e != nil {
		t.Fatal(e)
	}
	third, e := Build(c)
	if e != nil || third.CacheHit {
		t.Fatalf("modified output reused: %v", e)
	}
	note(t, c, "index.md", "---\npublish: false\n---\n# Private now\n")
	fourth, e := Build(c)
	if e != nil || fourth.CacheHit || len(fourth.Site.Notes) != 0 {
		t.Fatalf("policy change reused: %v", e)
	}
	c.Publishing.Mode = "implicit"
	fifth, e := Build(c)
	if e != nil || fifth.CacheHit {
		t.Fatalf("config change reused: %v", e)
	}
}

func TestCacheSeparatesVaultAndThemeRoots(t *testing.T) {
	c, d := setup(t)
	c.Build.CacheDirectory = filepath.Join(d, "cache")
	c.Theme.Directory = filepath.Join(d, "theme")
	if e := os.MkdirAll(c.Theme.Directory, 0755); e != nil {
		t.Fatal(e)
	}
	note(t, c, "index.md", "---\npublish: true\n---\n# Public until moved\n")
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	if e := os.Rename(filepath.Join(c.Content.Directory, "index.md"), filepath.Join(c.Theme.Directory, "index.md")); e != nil {
		t.Fatal(e)
	}
	r, e := Build(c)
	if e != nil {
		t.Fatal(e)
	}
	if r.CacheHit || len(r.Site.Notes) != 0 {
		t.Fatal("moving content out of the vault reused published output")
	}
}
