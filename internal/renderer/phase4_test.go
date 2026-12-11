package renderer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

func TestRenderPublicIndicesAndPaginatedNavigation(t *testing.T) {
	cfg := config.Defaults()
	cfg.Site.BaseURL = "https://notes.example.test/knowledge-base/"
	cfg.Graph.MaxNodes = 200
	dir := t.TempDir()
	home := &content.Note{RelativePath: "index.md", URL: "/", Title: "Home", Text: "welcome", HTML: "<p>Welcome.</p>"}
	source := &content.Note{
		RelativePath: "Research/Source.md", URL: "/research/source/", Title: "Source note", Aliases: []string{"Research alias"},
		Tags: []string{"research"}, Headings: []content.Heading{{Text: "Enumeration", ID: "enumeration"}},
		Text: "PUBLIC_SEARCH_SENTINEL useful technical note", Words: 300,
		Links: []content.Link{{Target: "Research/Target.md", URL: "/knowledge-base/research/target/", Kind: "link", Context: "See the target", Heading: "Enumeration"}},
		HTML:  `<p>PUBLIC_SEARCH_SENTINEL <a href="/knowledge-base/research/target/" data-note-url="/knowledge-base/research/target/">target</a></p>`,
	}
	target := &content.Note{
		RelativePath: "Research/Target.md", URL: "/research/target/", Title: "Target note", Tags: []string{"research"}, Text: "target text",
		Backlinks: []content.Link{{Target: source.RelativePath, URL: "/knowledge-base/research/source/", Context: "See the target", Heading: "Enumeration"}},
	}
	notIndexed := &content.Note{RelativePath: "Research/NoIndex.md", URL: "/research/no-index/", Title: "No index note", NoIndex: true, Text: "NOINDEX_SENTINEL private search text"}
	notes := []*content.Note{home, source, target, notIndexed}
	for i := 0; i < 102; i++ {
		notes = append(notes, &content.Note{RelativePath: filepath.ToSlash(filepath.Join("Notes", strings.Repeat("n", 3)+string(rune('a'+i%26))+"-"+itoa(i)+".md")), URL: "/notes/" + itoa(i) + "/", Title: "Additional note " + itoa(i), Text: "more searchable text"})
	}
	if err := Render(dir, cfg, &content.Site{Notes: notes}); err != nil {
		t.Fatal(err)
	}

	manifestBytes, err := os.ReadFile(filepath.Join(dir, "search", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest searchManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Count != len(notes)-1 || len(manifest.Shards) != 1 {
		t.Fatalf("unexpected search manifest: %+v", manifest)
	}
	shard, err := os.ReadFile(filepath.Join(dir, "search", "shards", "0000.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(shard), "PUBLIC_SEARCH_SENTINEL") || strings.Contains(string(shard), "NOINDEX_SENTINEL") {
		t.Fatal("search shard did not preserve public-only and noindex boundaries")
	}
	if !strings.Contains(string(shard), "Research alias") || !strings.Contains(string(shard), "Enumeration") {
		t.Fatal("search shard is missing aliases or headings")
	}

	graphBytes, err := os.ReadFile(filepath.Join(dir, "graph", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	var graph graphData
	if err := json.Unmarshal(graphBytes, &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.Edges) == 0 {
		t.Fatalf("graph did not include relationships: nodes=%d edges=%d", len(graph.Nodes), len(graph.Edges))
	}
	noteNodes, tagNodes := 0, 0
	for _, node := range graph.Nodes {
		if node.Kind == "tag" {
			tagNodes++
		} else {
			noteNodes++
		}
	}
	if noteNodes != len(notes) || tagNodes == 0 {
		t.Fatalf("graph did not include public notes and tag hubs: notes=%d tags=%d edges=%d", noteNodes, tagNodes, len(graph.Edges))
	}

	for _, path := range []string{"browse/index.html", "browse/page/2/index.html", "tags/index.html", "tags/research/index.html", "research/source/preview.json"} {
		if _, err := os.Stat(filepath.Join(dir, path)); err != nil {
			t.Errorf("expected generated artifact %s: %v", path, err)
		}
	}
	page2, _ := os.ReadFile(filepath.Join(dir, "browse/page/2/index.html"))
	if !strings.Contains(string(page2), "Page 2 of 2") || !strings.Contains(string(page2), `href="/knowledge-base/browse/"`) {
		t.Fatal("browse pagination does not link back to the first page")
	}
	notePage, _ := os.ReadFile(filepath.Join(dir, "research/source/index.html"))
	if !strings.Contains(string(notePage), `data-note-url="/knowledge-base/research/target/"`) {
		t.Fatal("resolved internal link is missing its public preview target")
	}
	noIndexPage, _ := os.ReadFile(filepath.Join(dir, "research/no-index/index.html"))
	if !strings.Contains(string(noIndexPage), `name="robots" content="noindex,nofollow"`) || strings.Contains(string(noIndexPage), `<link rel="canonical"`) {
		t.Fatal("noindex page must suppress crawler indexing and canonical URLs")
	}
}

func TestExplorerIncludesAllNotesAndKeepsCurrentFolderContext(t *testing.T) {
	notes := make([]*content.Note, 0, 800)
	for i := 0; i < 800; i++ {
		notes = append(notes, &content.Note{RelativePath: "Research/Note-" + itoa(i) + ".md", URL: "/research/" + itoa(i) + "/", Title: "Note " + itoa(i)})
	}
	sortNotes(notes, "name")
	navigation := newNavigationIndex("/", notes)
	current := notes[760]
	root := navigation.tree(current)
	if countTreeNotes(root) != len(notes) {
		t.Fatalf("navigation tree has %d notes, want %d", countTreeNotes(root), len(notes))
	}
	if !containsActive(root) {
		t.Fatal("current note was omitted from the explorer")
	}
	if len(root.Folders) != 1 || !root.Folders[0].Open {
		t.Fatal("current folder context is not expanded in the explorer")
	}
}

func TestExplorerShowsAllDirectoriesAndNotes(t *testing.T) {
	notes := make([]*content.Note, 0, 600)
	for i := 0; i < 600; i++ {
		path := "Folder-" + itoa(i) + "/Note.md"
		notes = append(notes, &content.Note{RelativePath: path, URL: "/" + strings.ToLower(path[:len(path)-3]) + "/", Title: "Note"})
	}
	sortNotes(notes, "name")
	root := newNavigationIndex("/", notes).tree(nil)
	if len(root.Folders) != len(notes) {
		t.Fatalf("explorer shows %d directories, want %d", len(root.Folders), len(notes))
	}
	if root.Count != len(notes) {
		t.Fatalf("explorer shows %d notes, want %d", root.Count, len(notes))
	}
	if countTreeNotes(root) != len(notes) {
		t.Fatalf("explorer contains %d note links, want %d", countTreeNotes(root), len(notes))
	}
}

func TestEmptySearchAndGraphIndexesAreValidArrays(t *testing.T) {
	dir := t.TempDir()
	if err := Render(dir, config.Defaults(), &content.Site{}); err != nil {
		t.Fatal(err)
	}
	searchBytes, err := os.ReadFile(filepath.Join(dir, "search", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(searchBytes), `"shards":null`) {
		t.Fatalf("empty search manifest should encode an empty shard array: %s", searchBytes)
	}
	graphBytes, err := os.ReadFile(filepath.Join(dir, "graph", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(graphBytes), `"nodes":[]`) || !strings.Contains(string(graphBytes), `"edges":[]`) {
		t.Fatalf("empty graph should encode empty arrays: %s", graphBytes)
	}
}

func TestThemeOverrideAndPreviewIndexingRules(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "theme", "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	templatePath := filepath.Join(root, "theme", "templates", "page.html")
	if err := os.WriteFile(templatePath, []byte(`<html><body><h1>{{.Title}}</h1><div>{{.HTML}}</div></body></html>`), 0o600); err != nil {
		t.Fatal(err)
	}
	cssPath := filepath.Join(root, "theme", "custom.css")
	if err := os.WriteFile(cssPath, []byte(`.prose { max-width: 62ch; }`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Theme.Directory = filepath.Join(root, "theme")
	cfg.Site.BaseURL = "https://notes.example.test/notes/"
	cfg.Preview = true
	note := &content.Note{RelativePath: "index.md", URL: "/", Title: "Preview note", HTML: `<p>Rendered safely</p>`}
	output := filepath.Join(root, "dist")
	if err := Render(output, cfg, &content.Site{Notes: []*content.Note{note}}); err != nil {
		t.Fatal(err)
	}
	page, _ := os.ReadFile(filepath.Join(output, "index.html"))
	if !strings.Contains(string(page), "<h1>Preview note</h1>") || strings.Contains(string(page), `rel="canonical"`) {
		t.Fatal("trusted template override or preview canonical suppression failed")
	}
	assetNames, err := os.ReadDir(filepath.Join(output, "assets"))
	if err != nil {
		t.Fatal(err)
	}
	foundCustom := false
	for _, entry := range assetNames {
		if strings.HasPrefix(entry.Name(), "custom.") && strings.HasSuffix(entry.Name(), ".css") {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Fatal("owner custom CSS was not embedded as a fingerprinted asset")
	}
}

func itoa(value int) string {
	return strconv.Itoa(value)
}

func countTreeNotes(folder *navFolder) int {
	if folder == nil {
		return 0
	}
	count := len(folder.Notes)
	for _, child := range folder.Folders {
		count += countTreeNotes(child)
	}
	return count
}

func containsActive(folder *navFolder) bool {
	if folder == nil {
		return false
	}
	for _, note := range folder.Notes {
		if note.Active {
			return true
		}
	}
	for _, child := range folder.Folders {
		if containsActive(child) {
			return true
		}
	}
	return false
}
