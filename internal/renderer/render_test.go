package renderer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

func TestRenderStaticPagesWithBasePath(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Site.Title = `<script>Site</script>`
	cfg.Site.BaseURL = "https://notes.example.test/knowledge-base/"
	source := &content.Note{
		RelativePath: "Research/Source.md", URL: "/research/source/", Title: "Source <note>",
		Description: `A "quoted" description`, Tags: []string{"research"}, Words: 300, Created: "2026-01-01", CreatedAt: "2026-01-01T09:30:00+07:00", Updated: "2026-01-02", UpdatedAt: "2026-01-02T16:45:00Z",
		Headings:  []content.Heading{{Level: 2, Text: "Methods", ID: "methods"}},
		HTML:      `<p>Published body.</p><h2 id="methods">Methods</h2>`,
		Backlinks: []content.Link{{URL: "/knowledge-base/", Label: "ignored anchor label"}},
	}
	home := &content.Note{RelativePath: "index.md", URL: "/", Title: "Home", HTML: `<p>Home body.</p>`}
	site := &content.Site{Notes: []*content.Note{home, source}}
	if err := Render(dir, cfg, site); err != nil {
		t.Fatal(err)
	}

	checks := map[string][]string{
		"index.html":                 {"Home body.", `href="/knowledge-base/research/source/"`, "assets/site."},
		"research/source/index.html": {"Published body.", `href="#methods"`, `href="/knowledge-base/"`, "Home", `datetime="2026-01-02T16:45:00Z"`, "Last updated", "Jan 2, 2026 at 4:45 PM UTC", `datetime="2026-01-01T09:30:00&#43;07:00"`, "Created", "Jan 1, 2026 at 9:30 AM UTC&#43;07:00", `class="metadata-tags"`},
		"404.html":                   {"Page not found", `href="/knowledge-base/"`},
	}
	for path, needles := range checks {
		data, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, needle := range needles {
			if !strings.Contains(string(data), needle) {
				t.Errorf("%s missing %q", path, needle)
			}
		}
	}
	page, _ := os.ReadFile(filepath.Join(dir, "research/source/index.html"))
	if strings.Contains(string(page), "<script>Site</script>") {
		t.Fatal("site title was not escaped")
	}
	if !strings.Contains(string(page), "&lt;script&gt;Site&lt;/script&gt;") {
		t.Fatal("escaped site title missing")
	}
	if !strings.Contains(string(page), "Source &lt;note&gt;") {
		t.Fatal("note title was not escaped")
	}
	if !strings.Contains(string(page), "href=\"/knowledge-base/\">Home</a>") {
		t.Fatal("breadcrumb did not receive base path")
	}
	if !strings.Contains(string(page), `Linked from</h2><ul><li><a href="/knowledge-base/">Home</a>`) {
		t.Fatal("base path was incorrectly added a second time to backlink URL")
	}
	if strings.Contains(string(page), `href="/knowledge-base/Research/"`) {
		t.Fatal("breadcrumb links to a folder route that is not generated")
	}
	if !strings.Contains(string(page), `<details class="breadcrumb-folder" aria-current="page"><summary>Research</summary>`) || !strings.Contains(string(page), `href="/knowledge-base/research/source/" title="Source &lt;note&gt;" aria-current="page">Source &lt;note&gt;</a>`) {
		t.Fatal("folder breadcrumb should offer a menu of notes in that folder")
	}
	homePage, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if strings.Contains(string(homePage), `class="breadcrumbs"`) {
		t.Fatal("home page should not render an empty breadcrumb trail")
	}
	assets, err := os.ReadDir(filepath.Join(dir, "assets"))
	if err != nil {
		t.Fatal(err)
	}
	if len(assets) < 5 {
		t.Fatalf("expected fingerprinted theme and feature assets, got %d assets", len(assets))
	}
	for _, required := range []struct{ prefix, suffix string }{{"site.", ".css"}, {"site.", ".js"}, {"search.", ".js"}, {"graph.", ".js"}, {"diagrams.", ".js"}} {
		found := false
		for _, asset := range assets {
			if !asset.IsDir() && strings.HasPrefix(asset.Name(), required.prefix) && strings.HasSuffix(asset.Name(), required.suffix) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("fingerprinted asset %q*%s was not generated", required.prefix, required.suffix)
		}
	}
	for _, asset := range assets {
		if !asset.IsDir() && asset.Name() != "THIRD_PARTY_NOTICES.txt" && !strings.Contains(asset.Name(), ".") {
			t.Errorf("asset %q is not fingerprinted", asset.Name())
		}
	}
}

func TestRenderRejectsUnsafeAndDuplicateRoutes(t *testing.T) {
	cfg := config.Defaults()
	for _, tc := range []struct {
		name  string
		notes []*content.Note
	}{
		{name: "traversal", notes: []*content.Note{{RelativePath: "escape.md", URL: "/../outside/"}}},
		{name: "duplicate", notes: []*content.Note{{RelativePath: "a.md", URL: "/same/"}, {RelativePath: "b.md", URL: "/same/"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Render(t.TempDir(), cfg, &content.Site{Notes: tc.notes})
			if err == nil {
				t.Fatal("expected route error")
			}
		})
	}
}

func TestRoutePathDecodesEscapedSegmentsExactlyOnce(t *testing.T) {
	path, err := routePath("/r%C3%A9sum%C3%A9/")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("résumé", "index.html"); path != want {
		t.Fatalf("got %q, want %q", path, want)
	}
	for _, unsafe := range []string{"/private%2Fsecrets/", "/%2e%2e/private/", "/%252e%252e/", "/note/?draft=true", "/note/#heading", "/C%3A/escape/", "/CON/"} {
		if _, err := routePath(unsafe); err == nil {
			t.Errorf("routePath(%q) unexpectedly succeeded", unsafe)
		}
	}
}

func TestRenderWritesEscapedUnicodeRouteToDecodedPath(t *testing.T) {
	cfg := config.Defaults()
	dir := t.TempDir()
	note := &content.Note{RelativePath: "résumé.md", URL: "/r%C3%A9sum%C3%A9/", Title: "Résumé"}
	if err := Render(dir, cfg, &content.Site{Notes: []*content.Note{note}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "résumé", "index.html")); err != nil {
		t.Fatalf("decoded route output missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "r%C3%A9sum%C3%A9", "index.html")); !os.IsNotExist(err) {
		t.Fatal("renderer created an output directory containing URL escapes")
	}
}

func TestRenderBacklinkURLsWithoutBasePath(t *testing.T) {
	cfg := config.Defaults()
	dir := t.TempDir()
	root := &content.Note{RelativePath: "index.md", URL: "/", Title: "Home"}
	child := &content.Note{RelativePath: "Research/Child.md", URL: "/research/child/", Title: "Child", Backlinks: []content.Link{{URL: "/", Label: "Home"}}}
	if err := Render(dir, cfg, &content.Site{Notes: []*content.Note{root, child}}); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "research/child/index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), `Linked from</h2><ul><li><a href="/">Home</a>`) {
		t.Fatal("root backlink URL was not preserved")
	}
}

func TestRenderEmptySiteCreatesUsableHomepage(t *testing.T) {
	cfg := config.Defaults()
	cfg.Site.Title = "Reading Room"
	dir := t.TempDir()
	if err := Render(dir, cfg, &content.Site{}); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "Reading Room") || !strings.Contains(string(page), "No public notes have been published yet") {
		t.Fatal("empty site fallback is not useful")
	}
}

func TestRenderCreatesHomepageWhenNoIndexNoteExists(t *testing.T) {
	cfg := config.Defaults()
	cfg.Site.BaseURL = "https://example.test/notes/"
	dir := t.TempDir()
	site := &content.Site{Notes: []*content.Note{{RelativePath: "Research/Overview.md", URL: "/research/overview/", Title: "Overview"}}}
	if err := Render(dir, cfg, site); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "This site has no homepage note yet") || !strings.Contains(string(page), `href="/notes/research/overview/">Overview</a>`) {
		t.Fatal("fallback homepage does not link to a published note")
	}
}

func TestGeneratedPagesUseContextualControlsAndPublicTitles(t *testing.T) {
	cfg := config.Defaults()
	dir := t.TempDir()
	note := &content.Note{RelativePath: "Research/Internal-source-name.md", URL: "/research/clear-title/", Title: "Clear title", Description: "A clear summary.", Tags: []string{"research"}}
	if err := Render(dir, cfg, &content.Site{Notes: []*content.Note{note}}); err != nil {
		t.Fatal(err)
	}
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	article := read("research/clear-title/index.html")
	if !strings.Contains(article, `aria-label="Reading preferences"`) {
		t.Fatal("note page is missing reading preferences")
	}
	if !strings.Contains(article, `class="reading-progress"`) {
		t.Fatal("note page is missing the reading progress bar")
	}
	browse := read("browse/index.html")
	if strings.Contains(browse, `aria-label="Reading preferences"`) {
		t.Fatal("browse page should not show article reading preferences")
	}
	if strings.Contains(browse, "Internal-source-name.md") || !strings.Contains(browse, "Clear title") {
		t.Fatal("browse page should use public titles without source filenames")
	}
	for _, needle := range []string{`class="archive-title"`, `class="archive-summary"`, `class="archive-folder"`, `class="archive-tag"`} {
		if !strings.Contains(browse, needle) {
			t.Fatalf("browse rows missing %q", needle)
		}
	}
	tags := read("tags/index.html")
	if !strings.Contains(tags, "1 note") || strings.Contains(tags, "1 notes") {
		t.Fatal("tag index should use singular note counts")
	}
}

func TestArticleDisclosuresKeepNavigationAvailable(t *testing.T) {
	data := pageData{
		ArticlePage: true, TOCEnabled: true, ShowRelated: true, ShowBacklinks: true,
		LocalGraphURL: "/assets/local.json",
		Headings:      []content.Heading{{Level: 2, Text: "Overview", ID: "overview"}, {Level: 4, Text: "Detail <safe>", ID: "detail"}},
		Related:       []navNote{{Title: "Related", URL: "/related/"}},
		Backlinks:     []navNote{{Title: "Incoming", URL: "/incoming/"}},
	}
	var output strings.Builder
	if err := pageTemplate.Execute(&output, data); err != nil {
		t.Fatal(err)
	}
	html := output.String()
	for _, needle := range []string{`class="icon-button reading-menu-trigger js-only"`, `id="reading-tools" class="reading-tools" popover="auto"`, `class="icon-button wrap-code-toggle"`, `class="icon-button reader-mode-toggle"`, `class="reading-progress"`, `href="#overview"`, `<details class="toc-deeper"><summary>More headings</summary><a class="level-4" href="#detail">Detail &lt;safe&gt;</a>`, `<section class="context-section local-graph"`, `id="graph-dialog"`, `aria-controls="graph-dialog"`, `href="/related/"`} {
		if !strings.Contains(html, needle) {
			t.Errorf("article missing %q", needle)
		}
	}
	if strings.Contains(html, `<details class="context-section local-graph"`) {
		t.Error("local graph must remain expanded without a collapse control")
	}
	data.ShowRelated = false
	data.ShowBacklinks = false
	output.Reset()
	if err := pageTemplate.Execute(&output, data); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), `href="/related/"`) || strings.Contains(output.String(), `href="/incoming/"`) {
		t.Error("disabled relationship lists must stay hidden on desktop and mobile")
	}
}
