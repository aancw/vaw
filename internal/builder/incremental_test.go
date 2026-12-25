package builder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageCacheReusesUnchangedPages(t *testing.T) {
	c, _ := setup(t)
	note(t, c, "index.md", "---\npublish: true\n---\n# Welcome\n")
	note(t, c, "Other.md", "---\npublish: true\n---\n# Other\n")
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	before, e := os.ReadFile(filepath.Join(c.Output.Directory, "other", "index.html"))
	if e != nil {
		t.Fatal(e)
	}
	// Change only one note. The other note is independent, so its page must
	// stay byte-identical and the changed page must show the new text.
	note(t, c, "index.md", "---\npublish: true\n---\n# Welcome changed\n")
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	after, e := os.ReadFile(filepath.Join(c.Output.Directory, "other", "index.html"))
	if e != nil {
		t.Fatal(e)
	}
	if string(before) != string(after) {
		t.Fatal("unchanged note page changed on rebuild")
	}
	index, e := os.ReadFile(filepath.Join(c.Output.Directory, "index.html"))
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(index), "Welcome changed") {
		t.Fatal("changed note was served stale")
	}
	// Unpublishing must remove the page even when the cache knows it.
	note(t, c, "Other.md", "---\npublish: false\n---\n# Other\n")
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(c.Output.Directory, "other", "index.html")); !os.IsNotExist(e) {
		t.Fatalf("unpublished page survived rebuild: %v", e)
	}
}

func TestPageCacheDisabledWithoutIncremental(t *testing.T) {
	c, d := setup(t)
	c.Build.Incremental = false
	note(t, c, "index.md", "---\npublish: true\n---\n# Welcome\n")
	if _, e := Build(c); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(d, "cache")); !os.IsNotExist(e) {
		t.Fatal("page cache written while incremental builds are disabled")
	}
}
