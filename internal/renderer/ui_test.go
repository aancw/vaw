package renderer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

func TestCuratedNavigationUsesOnlyEligibleNotes(t *testing.T) {
	cfg := config.Defaults()
	cfg.Navigation.Groups = []config.NavigationGroup{
		{Title: "Start here", Notes: []string{"z.md", "private.md", "a.md", "z.md"}},
		{Title: "Private group", Notes: []string{"private.md"}},
	}
	a := &content.Note{RelativePath: "a.md", Title: "Alpha", URL: "/a/", Text: "Alpha A useful introduction.", Headings: []content.Heading{{Level: 1, Text: "Alpha"}}}
	z := &content.Note{RelativePath: "z.md", Title: "Zulu", URL: "/z/"}
	notes := orderNavigation([]*content.Note{a, z}, cfg.Navigation.Groups)
	if len(notes) != 2 || notes[0] != z || notes[1] != a {
		t.Fatalf("incorrect order: %+v", notes)
	}
	tree := newNavigationIndex("/", notes, cfg.Navigation.Groups...).tree(a)
	if tree.Count != 2 || len(tree.Groups) != 1 || !tree.Groups[0].Notes[1].Active {
		t.Fatalf("invalid grouped tree: %+v", tree)
	}
	dir := t.TempDir()
	if err := Render(dir, cfg, &content.Site{Notes: notes}); err != nil {
		t.Fatal(err)
	}
	page, _ := os.ReadFile(filepath.Join(dir, "a", "index.html"))
	if strings.Contains(string(page), "private.md") || strings.Contains(string(page), "Private group") || !strings.Contains(string(page), `previous-note" href="/z/"`) {
		t.Fatalf("invalid public navigation: %s", page)
	}
	if got := archiveItem(cfg, a, false).Description; got != "A useful introduction." {
		t.Fatalf("unexpected excerpt: %q", got)
	}
}

func TestExcerptKeepsSentenceThatStartsWithTitle(t *testing.T) {
	note := &content.Note{Title: "Configuration", Text: "Configuration is optional."}
	if got := noteExcerpt(note, 180); got != note.Text {
		t.Fatalf("excerpt lost part of its sentence: %q", got)
	}
	note.Headings = []content.Heading{{Level: 1, Text: "Configuration and settings"}}
	note.Text = "Configuration and settings Configuration is optional."
	if got := noteExcerpt(note, 180); got != "Configuration is optional." {
		t.Fatalf("excerpt retained a partial heading: %q", got)
	}
}

func TestArticleOutlineAndSidebarGraph(t *testing.T) {
	cfg := config.Defaults()
	note := &content.Note{Title: "Guide", RelativePath: "guide.md", Headings: []content.Heading{{Level: 1, Text: "Guide", ID: "guide"}}}
	data := makePage(cfg, newFolder(""), note, "/guide/", nil, "", "", "/graph/local/0.json", indexPointer(0), false, false, false, 1, 1)
	if len(data.Headings) != 0 || len(note.Headings) != 1 {
		t.Fatal("title outline removal mutated note metadata")
	}
	dir := t.TempDir()
	if err := renderPage(dir, "index.html", data, pageTemplate, nil, ""); err != nil {
		t.Fatal(err)
	}
	page, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if strings.Contains(string(page), `class="mobile-toc"`) || strings.Contains(string(page), `class="context-section page-outline"`) {
		t.Fatal("article without sections has a redundant outline")
	}
	for _, want := range []string{`class="context-panel"`, `class="context-section local-graph"`, `data-graph-url="/graph/local/0.json"`, `aria-label="Local note relationships"`, `aria-label="Open graph fullscreen"`} {
		if !strings.Contains(string(page), want) {
			t.Errorf("missing sidebar graph feature %q", want)
		}
	}
}
