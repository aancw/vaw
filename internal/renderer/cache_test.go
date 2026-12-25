package renderer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

func TestRenderWithOptionsReusesUnchangedPages(t *testing.T) {
	cfg := config.Defaults()
	first := &content.Note{RelativePath: "alpha.md", URL: "/alpha/", Title: "Alpha", HTML: "<p>Alpha body</p>", Text: "Alpha body"}
	second := &content.Note{RelativePath: "beta.md", URL: "/beta/", Title: "Beta", HTML: "<p>Beta body</p>", Text: "Beta body", Links: []content.Link{{Target: "alpha.md", URL: "/alpha/", Label: "Alpha"}}}
	second.Backlinks = []content.Link{{Target: "alpha.md", URL: "/alpha/", Label: "Alpha"}}
	first.Backlinks = []content.Link{{Target: "beta.md", URL: "/beta/", Label: "Beta"}}

	dir1 := t.TempDir()
	if err := RenderWithOptions(dir1, cfg, &content.Site{Notes: []*content.Note{first, second}}, RenderOptions{CachePath: filepath.Join(t.TempDir(), "pages.json"), PreviousOutput: dir1}); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(dir1, "alpha", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir1, "alpha", "preview.json")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(original), "Alpha body") {
		t.Fatal("first render missing alpha body")
	}

	dir2 := t.TempDir()
	cachePath := filepath.Join(t.TempDir(), "pages2.json")
	if err := RenderWithOptions(dir2, cfg, &content.Site{Notes: []*content.Note{first, second}}, RenderOptions{CachePath: cachePath, PreviousOutput: dir1}); err != nil {
		t.Fatal(err)
	}
	reused, err := os.ReadFile(filepath.Join(dir2, "alpha", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if string(reused) != string(original) {
		t.Fatal("cached page differs from first render")
	}
	if _, err := os.Stat(filepath.Join(dir2, "alpha", "preview.json")); err != nil {
		t.Fatal(err)
	}

	changed := *first
	changed.HTML = "<p>Alpha body changed</p>"
	changed.Text = "Alpha body changed"
	dir3 := t.TempDir()
	if err := RenderWithOptions(dir3, cfg, &content.Site{Notes: []*content.Note{&changed, second}}, RenderOptions{CachePath: cachePath, PreviousOutput: dir2}); err != nil {
		t.Fatal(err)
	}
	fresh, err := os.ReadFile(filepath.Join(dir3, "alpha", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(fresh), "Alpha body changed") {
		t.Fatal("changed note was served from cache")
	}
}

func TestRunParallelReturnsFirstErrorByJobOrder(t *testing.T) {
	err := runParallel(4, []func() error{
		func() error { return nil },
		func() error { return errString("second") },
		func() error { return errString("first") },
	})
	if err == nil || err.Error() != "second" {
		t.Fatalf("parallel error = %v, want second", err)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
