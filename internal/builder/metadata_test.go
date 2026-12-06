package builder

import (
	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMetadataOnlyIndexesEligibleNotesAndSuppressesPreview(t *testing.T) {
	c := config.Defaults()
	c.Site.BaseURL = "https://example.test/notes"
	s := &content.Site{Notes: []*content.Note{{Title: "Public", URL: "/public/", Text: "<script>plain code example</script>", Created: "2026-01-01", Updated: "2026-02-01"}, {Title: "Do not index", URL: "/hidden-from-index/", NoIndex: true}}}
	d := t.TempDir()
	if e := writeMetadata(d, c, s); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"sitemap.xml", "rss.xml", "robots.txt"} {
		b, e := os.ReadFile(filepath.Join(d, p))
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(string(b), "hidden-from-index") {
			t.Errorf("noindex note in %s", p)
		}
	}
	rss, e := os.ReadFile(filepath.Join(d, "rss.xml"))
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(rss), "&amp;lt;script&amp;gt;") {
		t.Fatalf("RSS prose can be interpreted as HTML: %s", rss)
	}
	c.Preview = true
	d = t.TempDir()
	if e = writeMetadata(d, c, s); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(d, "sitemap.xml")); !os.IsNotExist(e) {
		t.Fatal("preview sitemap generated")
	}
	robots, _ := os.ReadFile(filepath.Join(d, "robots.txt"))
	if !strings.Contains(string(robots), "Disallow: /") {
		t.Fatal("preview robots allowed indexing")
	}
}

func TestBuildLockRejectsConcurrentWriter(t *testing.T) {
	d, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	out := filepath.Join(d, "dist")
	unlock, e := acquireBuildLock(out)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = acquireBuildLock(out); e == nil {
		t.Fatal("second writer acquired lock")
	}
	unlock()
	unlock, e = acquireBuildLock(out)
	if e != nil {
		t.Fatal(e)
	}
	unlock()
}
