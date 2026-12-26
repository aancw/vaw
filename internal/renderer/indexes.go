package renderer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

const searchShardSize = 1000
const maxLocalGraphNodes = 120
const maxGlobalGraphTags = 120

type searchDocument struct {
	Title    string   `json:"title"`
	URL      string   `json:"url"`
	Aliases  []string `json:"aliases,omitempty"`
	Headings []string `json:"headings,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Path     string   `json:"path"`
	Content  string   `json:"content,omitempty"`
}
type searchManifest struct {
	Version int      `json:"version"`
	Count   int      `json:"count"`
	Shards  []string `json:"shards"`
}
type graphNode struct {
	ID     int      `json:"id"`
	Label  string   `json:"label"`
	URL    string   `json:"url"`
	Tags   []string `json:"tags,omitempty"`
	Folder string   `json:"folder,omitempty"`
	Kind   string   `json:"kind,omitempty"`
	Tag    string   `json:"tag,omitempty"`
}
type graphEdge struct {
	From int    `json:"from"`
	To   int    `json:"to"`
	Kind string `json:"kind,omitempty"`
}
type graphData struct {
	Nodes     []graphNode `json:"nodes"`
	Edges     []graphEdge `json:"edges"`
	Truncated bool        `json:"truncated,omitempty"`
	// Total is the number of note nodes before any size limit was applied.
	// The UI uses it to report how many notes a truncated graph omits.
	Total int `json:"total,omitempty"`
}
type relationshipGraph struct {
	nodes     []graphNode
	edges     []graphEdge
	byPath    map[string]int
	byURL     map[string]int
	adjacency [][]int
	incident  [][]int
}

func writeSearchIndex(output, basePath string, cfg config.Config, notes []*content.Note) (string, error) {
	if !cfg.Search.Enabled {
		return "", nil
	}
	documents := make([]searchDocument, 0, len(notes))
	for _, note := range notes {
		if note == nil || note.NoIndex {
			continue
		}
		doc := searchDocument{Title: displayTitle(note), URL: publicURL(basePath, note.URL), Aliases: note.Aliases, Tags: note.Tags, Path: filepath.ToSlash(note.RelativePath)}
		if cfg.Search.IndexHeadings {
			for _, heading := range note.Headings {
				doc.Headings = append(doc.Headings, heading.Text)
			}
		}
		if cfg.Search.IndexContent {
			doc.Content = note.Text
		}
		documents = append(documents, doc)
	}
	manifest := searchManifest{Version: 1, Count: len(documents), Shards: []string{}}
	for start, index := 0, 0; start < len(documents); start, index = start+searchShardSize, index+1 {
		end := start + searchShardSize
		if end > len(documents) {
			end = len(documents)
		}
		name := fmt.Sprintf("%04d.json", index)
		data, err := json.Marshal(documents[start:end])
		if err != nil {
			return "", fmt.Errorf("encode search shard: %w", err)
		}
		if err := writeFile(filepath.Join(output, "search", "shards", name), data); err != nil {
			return "", fmt.Errorf("write search shard: %w", err)
		}
		manifest.Shards = append(manifest.Shards, joinURL(basePath, "search/shards/"+name))
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return "", fmt.Errorf("encode search manifest: %w", err)
	}
	if err := writeFile(filepath.Join(output, "search", "index.json"), data); err != nil {
		return "", fmt.Errorf("write search manifest: %w", err)
	}
	return joinURL(basePath, "search/index.json"), nil
}

func buildRelationshipGraph(basePath string, notes []*content.Note, includeTags bool) relationshipGraph {
	g := relationshipGraph{nodes: make([]graphNode, len(notes)), byPath: make(map[string]int, len(notes)), byURL: make(map[string]int, len(notes)), adjacency: make([][]int, len(notes)), incident: make([][]int, len(notes))}
	for i, note := range notes {
		if note == nil {
			continue
		}
		url := publicURL(basePath, note.URL)
		g.nodes[i] = graphNode{ID: i, Label: displayTitle(note), URL: url, Tags: append([]string(nil), note.Tags...), Folder: filepath.ToSlash(filepath.Dir(note.RelativePath))}
		if g.nodes[i].Folder == "." {
			g.nodes[i].Folder = ""
		}
		g.byPath[normalizePath(note.RelativePath)] = i
		g.byURL[url] = i
	}
	seen := make(map[[2]int]struct{})
	for from, note := range notes {
		if note == nil {
			continue
		}
		for _, link := range note.Links {
			to, ok := g.byPath[normalizePath(link.Target)]
			if !ok {
				to, ok = g.byURL[link.URL]
			}
			if !ok || from == to {
				continue
			}
			key := [2]int{from, to}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			edgeIndex := len(g.edges)
			g.edges = append(g.edges, graphEdge{From: from, To: to, Kind: "link"})
			g.incident[from] = append(g.incident[from], edgeIndex)
			g.incident[to] = append(g.incident[to], edgeIndex)
			g.adjacency[from] = append(g.adjacency[from], to)
			g.adjacency[to] = append(g.adjacency[to], from)
		}
	}
	if includeTags {
		tagIDs := make(map[string]int)
		for from, note := range notes {
			if note == nil {
				continue
			}
			seenTag := make(map[int]bool, len(note.Tags))
			for _, raw := range note.Tags {
				name := strings.TrimSpace(strings.TrimPrefix(raw, "#"))
				if name == "" {
					continue
				}
				key := strings.ToLower(name)
				id, exists := tagIDs[key]
				if !exists {
					id = len(g.nodes)
					g.nodes = append(g.nodes, graphNode{ID: id, Label: "#" + name, URL: publicURL(basePath, tagURL(name)), Kind: "tag", Tag: name})
					g.adjacency = append(g.adjacency, nil)
					g.incident = append(g.incident, nil)
					tagIDs[key] = id
				}
				if seenTag[id] {
					continue
				}
				seenTag[id] = true
				pair := [2]int{from, id}
				if _, duplicate := seen[pair]; duplicate {
					continue
				}
				seen[pair] = struct{}{}
				edgeIndex := len(g.edges)
				g.edges = append(g.edges, graphEdge{From: from, To: id, Kind: "tag"})
				g.incident[from] = append(g.incident[from], edgeIndex)
				g.incident[id] = append(g.incident[id], edgeIndex)
				g.adjacency[from] = append(g.adjacency[from], id)
				g.adjacency[id] = append(g.adjacency[id], from)
			}
		}
	}
	for _, neighbors := range g.adjacency {
		sort.Ints(neighbors)
	}
	sort.Slice(g.edges, func(i, j int) bool {
		if g.edges[i].From == g.edges[j].From {
			return g.edges[i].To < g.edges[j].To
		}
		return g.edges[i].From < g.edges[j].From
	})
	for i := range g.incident {
		g.incident[i] = nil
	}
	for edgeIndex, edge := range g.edges {
		g.incident[edge.From] = append(g.incident[edge.From], edgeIndex)
		g.incident[edge.To] = append(g.incident[edge.To], edgeIndex)
	}
	return g
}

func (g relationshipGraph) publicGraph(maxNodes int) graphData {
	if maxNodes <= 0 {
		maxNodes = len(g.nodes)
	}
	degree := make([]int, len(g.nodes))
	for _, edge := range g.edges {
		degree[edge.From]++
		degree[edge.To]++
	}
	selected := make([]int, 0, len(g.nodes))
	for i := range g.nodes {
		if g.nodes[i].Kind != "tag" {
			selected = append(selected, i)
		}
	}
	sort.Slice(selected, func(i, j int) bool {
		a, b := selected[i], selected[j]
		if degree[a] == degree[b] {
			aa, bb := strings.ToLower(g.nodes[a].Label), strings.ToLower(g.nodes[b].Label)
			if aa == bb {
				return g.nodes[a].URL < g.nodes[b].URL
			}
			return aa < bb
		}
		return degree[a] > degree[b]
	})
	total := len(selected)
	truncated := total > maxNodes
	if truncated {
		selected = selected[:maxNodes]
	}
	keep := make(map[int]bool, len(selected))
	for _, id := range selected {
		keep[id] = true
	}
	// Tags connect notes even when they have no explicit links. Every tag on a
	// selected note gets a hub (capped below) so filtering by any tag keeps its
	// connection visible; local graphs use the same model.
	tagCount := make(map[int]int)
	for _, id := range selected {
		for _, neighbor := range g.adjacency[id] {
			if g.nodes[neighbor].Kind == "tag" {
				tagCount[neighbor]++
			}
		}
	}
	tagIDs := make([]int, 0, len(tagCount))
	for id := range tagCount {
		tagIDs = append(tagIDs, id)
	}
	sort.Slice(tagIDs, func(i, j int) bool {
		a, b := tagIDs[i], tagIDs[j]
		if tagCount[a] != tagCount[b] {
			return tagCount[a] > tagCount[b]
		}
		return strings.ToLower(g.nodes[a].Label) < strings.ToLower(g.nodes[b].Label)
	})
	if len(tagIDs) > maxGlobalGraphTags {
		tagIDs = tagIDs[:maxGlobalGraphTags]
	}
	for _, id := range tagIDs {
		keep[id] = true
	}
	sort.Slice(selected, func(i, j int) bool {
		a, b := selected[i], selected[j]
		aa, bb := strings.ToLower(g.nodes[a].Label), strings.ToLower(g.nodes[b].Label)
		if aa == bb {
			return g.nodes[a].URL < g.nodes[b].URL
		}
		return aa < bb
	})
	data := graphData{Truncated: truncated, Total: total, Nodes: []graphNode{}, Edges: []graphEdge{}}
	for _, id := range selected {
		data.Nodes = append(data.Nodes, g.nodes[id])
	}
	for _, id := range tagIDs {
		data.Nodes = append(data.Nodes, g.nodes[id])
	}
	for _, edge := range g.edges {
		if keep[edge.From] && keep[edge.To] {
			data.Edges = append(data.Edges, edge)
		}
	}
	return data
}

func (g relationshipGraph) localGraph(id, depth int) graphData {
	if id < 0 || id >= len(g.nodes) {
		return graphData{}
	}
	selected := map[int]bool{id: true}
	edgeSet := make(map[int]bool)
	truncated := false
	// hasLink reports whether a and b are joined by a note link edge.
	hasLink := func(a, b int) bool {
		for _, edgeIndex := range g.incident[a] {
			if g.edges[edgeIndex].Kind != "link" {
				continue
			}
			other := g.edges[edgeIndex].From
			if other == a {
				other = g.edges[edgeIndex].To
			}
			if other == b {
				return true
			}
		}
		return false
	}
	// add marks neighbor selected and records the edge, respecting the cap.
	add := func(neighbor, edgeIndex int, next *[]int) bool {
		if selected[neighbor] {
			edgeSet[edgeIndex] = true
			return true
		}
		if len(selected) >= maxLocalGraphNodes {
			truncated = true
			return false
		}
		selected[neighbor] = true
		*next = append(*next, neighbor)
		edgeSet[edgeIndex] = true
		return true
	}
	frontier := []int{id}
	for level := 0; level < depth && len(frontier) > 0 && len(selected) < maxLocalGraphNodes; level++ {
		next := []int{}
		// First pass: follow note link edges only. Direct links always win
		// over tag connections for the same neighbor.
		for _, current := range frontier {
			if g.nodes[current].Kind == "tag" {
				continue
			}
			for _, edgeIndex := range g.incident[current] {
				if g.edges[edgeIndex].Kind != "link" {
					continue
				}
				other := g.edges[edgeIndex].From
				if other == current {
					other = g.edges[edgeIndex].To
				}
				if !add(other, edgeIndex, &next) {
					break
				}
			}
		}
		// Second pass: follow tag hubs for every note in the frontier. A
		// neighbor already joined by a note link keeps the link edge, so
		// tag spokes to linked notes are skipped below.
		for _, current := range frontier {
			if g.nodes[current].Kind == "tag" {
				continue
			}
			for _, edgeIndex := range g.incident[current] {
				if g.edges[edgeIndex].Kind != "tag" {
					continue
				}
				hub := g.edges[edgeIndex].From
				if hub == current {
					hub = g.edges[edgeIndex].To
				}
				if !add(hub, edgeIndex, &next) {
					break
				}
			}
			// Expand the hub in the same level so a tag-only note reaches
			// the other notes sharing the tag, not just the hub itself.
			for _, edgeIndex := range g.incident[current] {
				if g.edges[edgeIndex].Kind != "tag" {
					continue
				}
				hub := g.edges[edgeIndex].From
				if hub == current {
					hub = g.edges[edgeIndex].To
				}
				if !selected[hub] {
					continue
				}
				for _, spoke := range g.incident[hub] {
					if g.edges[spoke].Kind != "tag" {
						continue
					}
					other := g.edges[spoke].From
					if other == hub {
						other = g.edges[spoke].To
					}
					if other == current || hasLink(id, other) {
						continue
					}
					if !add(other, spoke, &next) {
						break
					}
				}
			}
		}
		frontier = next
	}
	ids := make([]int, 0, len(selected))
	for noteID := range selected {
		ids = append(ids, noteID)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := ids[i], ids[j]
		left, right := strings.ToLower(g.nodes[a].Label), strings.ToLower(g.nodes[b].Label)
		if left == right {
			return g.nodes[a].URL < g.nodes[b].URL
		}
		return left < right
	})
	data := graphData{Truncated: truncated, Total: len(g.nodes), Nodes: []graphNode{}, Edges: []graphEdge{}}
	for _, noteID := range ids {
		data.Nodes = append(data.Nodes, g.nodes[noteID])
	}
	edgeIndices := make([]int, 0, len(edgeSet))
	for edgeIndex := range edgeSet {
		edgeIndices = append(edgeIndices, edgeIndex)
	}
	sort.Ints(edgeIndices)
	for _, edgeIndex := range edgeIndices {
		data.Edges = append(data.Edges, g.edges[edgeIndex])
	}
	return data
}




func writeGraphData(output, basePath string, cfg config.Config, notes []*content.Note, g relationshipGraph) (string, map[int]string, error) {
	localURLs := make(map[int]string)
	if !cfg.Graph.Enabled {
		return "", localURLs, nil
	}
	globalURL := ""
	if cfg.Graph.Global {
		data, err := json.Marshal(g.publicGraph(cfg.Graph.MaxNodes))
		if err != nil {
			return "", nil, fmt.Errorf("encode graph: %w", err)
		}
		if err := writeFile(filepath.Join(output, "graph", "data.json"), data); err != nil {
			return "", nil, fmt.Errorf("write graph data: %w", err)
		}
		globalURL = joinURL(basePath, "graph/data.json")
	}
	if cfg.Graph.Local {
		for i, note := range notes {
			if len(g.adjacency[i]) == 0 {
				continue
			}
			data, err := json.Marshal(g.localGraph(i, cfg.Graph.LocalDepth))
			if err != nil {
				return "", nil, fmt.Errorf("encode local graph: %w", err)
			}
			sum := sha256.Sum256([]byte(note.URL))
			name := hex.EncodeToString(sum[:12]) + ".json"
			if err := writeFile(filepath.Join(output, "graph", "local", name), data); err != nil {
				return "", nil, fmt.Errorf("write local graph: %w", err)
			}
			localURLs[i] = joinURL(basePath, "graph/local/"+name)
		}
	}
	return globalURL, localURLs, nil
}

func normalizePath(value string) string {
	return strings.ToLower(strings.Trim(filepath.ToSlash(value), "/"))
}
