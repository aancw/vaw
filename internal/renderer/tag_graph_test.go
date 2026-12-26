package renderer

import (
	"crypto/sha256"
	"encoding/hex"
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

func TestFrontmatterTagsConnectNotesInGraph(t *testing.T) {
	vault := t.TempDir()
	documents := map[string]string{
		"First clipping.md": `---
title: "First clipping"
publish: true
source: "https://example.com/first"
author:
published:
created: 2026-12-03
description:
tags:
  - "clippings"
---

Notes captured from a source article.
`,
		"Second clipping.md": `---
title: "Second clipping"
publish: true
source: "https://example.com/second"
author:
published:
created: 2026-12-04
description:
tags:
  - "clippings"
---

Another captured article.
`,
	}
	for name, contents := range documents {
		if err := os.WriteFile(filepath.Join(vault, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	site, err := content.Load(content.Options{Vault: vault, BasePath: "/", Mode: "explicit", FrontmatterKey: "publish", Include: []string{"**/*.md"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(site.Notes) != len(documents) {
		t.Fatalf("loaded %d notes, want %d", len(site.Notes), len(documents))
	}
	for _, note := range site.Notes {
		if len(note.Tags) != 1 || note.Tags[0] != "clippings" {
			t.Fatalf("frontmatter tags not loaded for %s: %v", note.Title, note.Tags)
		}
	}
	dir := t.TempDir()
	if err := Render(dir, config.Defaults(), site); err != nil {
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
	tagID := -1
	noteIDs := make(map[int]bool)
	for _, node := range graph.Nodes {
		if node.Kind == "tag" {
			if node.Tag == "clippings" {
				tagID = node.ID
			}
			continue
		}
		noteIDs[node.ID] = true
		if len(node.Tags) != 1 || node.Tags[0] != "clippings" {
			t.Fatalf("graph node lost frontmatter tags: %+v", node)
		}
	}
	if tagID < 0 {
		t.Fatalf("graph is missing the frontmatter tag hub: %+v", graph.Nodes)
	}
	if len(noteIDs) != len(documents) {
		t.Fatalf("graph has %d note nodes, want %d", len(noteIDs), len(documents))
	}
	connected := 0
	for _, edge := range graph.Edges {
		if (edge.From == tagID && noteIDs[edge.To]) || (edge.To == tagID && noteIDs[edge.From]) {
			connected++
		}
	}
	if connected != len(documents) {
		t.Fatalf("tag hub connects %d notes, want %d; edges=%+v", connected, len(documents), graph.Edges)
	}
}

func TestNestedFrontmatterTagsProduceHubsAndTagPages(t *testing.T) {
	notes := []*content.Note{
		{RelativePath: "10-areas/health/CONTEXT.md", URL: "/10-areas/health/context/", Title: "Health - Context", Tags: []string{"area/health"}},
		{RelativePath: "01-journal/2026/2026-02-18.md", URL: "/01-journal/2026/2026-02-18/", Title: "2026-02-18", Tags: []string{"area/health"}},
	}
	dir := t.TempDir()
	if err := Render(dir, config.Defaults(), &content.Site{Notes: notes}); err != nil {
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
	tagID := -1
	for _, node := range graph.Nodes {
		if node.Kind != "tag" {
			continue
		}
		if node.Tag != "area/health" || node.Label != "#area/health" || node.URL != "/tags/area/health/" {
			t.Fatalf("unexpected nested tag node: %+v", node)
		}
		tagID = node.ID
	}
	if tagID < 0 {
		t.Fatalf("graph is missing the nested tag hub: %+v", graph.Nodes)
	}
	connected := 0
	for _, edge := range graph.Edges {
		if edge.From == tagID || edge.To == tagID {
			connected++
		}
	}
	if connected != len(notes) {
		t.Fatalf("nested tag hub connects %d notes, want %d; edges=%+v", connected, len(notes), graph.Edges)
	}
	if _, err := os.Stat(filepath.Join(dir, "tags", "area", "health", "index.html")); err != nil {
		t.Fatalf("nested tag page missing: %v", err)
	}
}

func localGraphFor(t *testing.T, notes []*content.Note, url string) graphData {
	t.Helper()
	dir := t.TempDir()
	if err := Render(dir, config.Defaults(), &content.Site{Notes: notes}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "graph", "local", localGraphName(url)))
	if err != nil {
		t.Fatalf("local graph for %s missing: %v", url, err)
	}
	var data graphData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func localGraphName(url string) string {
	sum := sha256.Sum256([]byte(url))
	return hex.EncodeToString(sum[:12]) + ".json"
}

func TestLocalGraphExpandsSharedTags(t *testing.T) {
	notes := []*content.Note{
		{RelativePath: "a.md", URL: "/a/", Title: "A", Tags: []string{"shared"}},
		{RelativePath: "b.md", URL: "/b/", Title: "B", Tags: []string{"shared"}},
		{RelativePath: "c.md", URL: "/c/", Title: "C", Tags: []string{"other"}},
	}
	data := localGraphFor(t, notes, "/a/")
	titles := map[string]bool{}
	for _, node := range data.Nodes {
		titles[node.Label] = true
	}
	if !titles["B"] {
		t.Fatalf("tag-only note should reach its tag-mate B, got nodes %+v", data.Nodes)
	}
	if titles["C"] {
		t.Fatalf("unrelated note C leaked into the local graph: %+v", data.Nodes)
	}
	if len(data.Edges) == 0 {
		t.Fatal("tag expansion produced no edges")
	}
}

func TestLocalGraphPrefersNoteLinksOverTags(t *testing.T) {
	notes := []*content.Note{
		{RelativePath: "a.md", URL: "/a/", Title: "A", Tags: []string{"shared"}, Links: []content.Link{{Target: "b.md", URL: "/b/"}}},
		{RelativePath: "b.md", URL: "/b/", Title: "B", Tags: []string{"shared"}},
		{RelativePath: "c.md", URL: "/c/", Title: "C", Tags: []string{"shared"}},
	}
	data := localGraphFor(t, notes, "/a/")
	ids := map[string]int{}
	seen := map[string]bool{}
	for _, node := range data.Nodes {
		ids[node.Label] = node.ID
		seen[node.Label] = true
	}
	if !seen["A"] || !seen["B"] || !seen["C"] {
		t.Fatalf("expected A, B, and C in the local graph, got %+v", data.Nodes)
	}
	aID, bID := ids["A"], ids["B"]
	linkEdges, tagEdges := 0, 0
	for _, edge := range data.Edges {
		if edge.Kind == "link" && ((edge.From == aID && edge.To == bID) || (edge.From == bID && edge.To == aID)) {
			linkEdges++
		}
		if edge.Kind == "tag" {
			tagEdges++
		}
	}
	if linkEdges != 1 {
		t.Fatalf("A and B should be joined by exactly one link edge, got %d; edges=%+v", linkEdges, data.Edges)
	}
	if tagEdges == 0 {
		t.Fatalf("tag hub should still connect C, got no tag edges: %+v", data.Edges)
	}
}
