package renderer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

func tagGraphNotes() []*content.Note {
	return []*content.Note{
		{RelativePath: "a.md", URL: "/a/", Title: "A", Tags: []string{"shared"}},
		{RelativePath: "b.md", URL: "/b/", Title: "B", Tags: []string{"shared"}},
		{RelativePath: "c.md", URL: "/c/", Title: "C", Tags: []string{"solo"}},
	}
}

func TestTagGraphHubsAndTagOnlyLocalGraph(t *testing.T) {
	dir := t.TempDir()
	if err := Render(dir, config.Defaults(), &content.Site{Notes: tagGraphNotes()}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "graph", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	var graph graphData
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	sharedID, soloID := -1, -1
	for _, node := range graph.Nodes {
		if node.Kind != "tag" {
			continue
		}
		switch node.Tag {
		case "shared":
			sharedID = node.ID
		case "solo":
			soloID = node.ID
		}
		if node.Label != "#"+node.Tag || node.URL != "/tags/"+node.Tag+"/" {
			t.Fatalf("unexpected tag node: %+v", node)
		}
	}
	if sharedID < 0 || soloID < 0 {
		t.Fatalf("global graph is missing tag hubs: shared=%d solo=%d", sharedID, soloID)
	}
	linksTo := func(id int) int {
		linked := 0
		for _, edge := range graph.Edges {
			if edge.From == id || edge.To == id {
				linked++
			}
		}
		return linked
	}
	if linked := linksTo(sharedID); linked != 2 {
		t.Fatalf("shared tag hub has %d links, want 2", linked)
	}
	// A single-note tag still needs its hub so choosing that tag in the filter
	// keeps one connection instead of a lone, edge-less node.
	if linked := linksTo(soloID); linked != 1 {
		t.Fatalf("solo tag hub has %d links, want 1", linked)
	}

	localFiles, err := filepath.Glob(filepath.Join(dir, "graph", "local", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(localFiles) != 3 {
		t.Fatalf("tag-only notes should each get a local graph, got %d files", len(localFiles))
	}
	foundSolo := false
	for _, name := range localFiles {
		localRaw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var local graphData
		if err := json.Unmarshal(localRaw, &local); err != nil {
			t.Fatal(err)
		}
		for _, node := range local.Nodes {
			if node.Kind == "tag" && node.Tag == "solo" {
				foundSolo = true
			}
		}
	}
	if !foundSolo {
		t.Fatal("the solo tag is missing from its note's local graph")
	}
}

func TestTagGraphCanBeDisabled(t *testing.T) {
	cfg := config.Defaults()
	cfg.Graph.Tags = false
	dir := t.TempDir()
	if err := Render(dir, cfg, &content.Site{Notes: tagGraphNotes()}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "graph", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	var graph graphData
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	for _, node := range graph.Nodes {
		if node.Kind == "tag" {
			t.Fatalf("graph.tags=false still produced a tag node: %+v", node)
		}
	}
	localFiles, err := filepath.Glob(filepath.Join(dir, "graph", "local", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(localFiles) != 0 {
		t.Fatalf("tag-only notes should not get local graphs when graph.tags=false, got %d", len(localFiles))
	}
}
