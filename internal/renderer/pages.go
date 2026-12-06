package renderer

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

const (
	navigationLimit       = 80
	navigationGlobalLimit = 48
	navigationFolderLimit = navigationLimit - navigationGlobalLimit
	browsePageSize        = 100
	backlinkLimit         = 50
)

type generatedRoute struct {
	path  string
	owner string
}

type navigationIndex struct {
	basePath string
	global   []navNote
	folders  map[string][]navNote
}

func newNavigationIndex(basePath string, notes []*content.Note) *navigationIndex {
	index := &navigationIndex{basePath: basePath, folders: make(map[string][]navNote)}
	for _, note := range notes {
		item := navNote{Title: displayTitle(note), URL: publicURL(basePath, note.URL), Path: filepath.ToSlash(note.RelativePath)}
		if len(index.global) < navigationGlobalLimit {
			index.global = append(index.global, item)
		}
		folder := filepath.ToSlash(filepath.Dir(note.RelativePath))
		if folder == "." {
			folder = ""
		}
		index.folders[folder] = append(index.folders[folder], item)
	}
	for _, siblings := range index.folders {
		sort.Slice(siblings, func(i, j int) bool { return strings.ToLower(siblings[i].Path) < strings.ToLower(siblings[j].Path) })
	}
	return index
}

func (index *navigationIndex) tree(current *content.Note) *navFolder {
	root := newFolder("")
	selected := make(map[string]navNote, navigationLimit)
	for _, item := range index.global {
		selected[item.Path] = item
	}
	if current != nil && current.RelativePath != "" {
		folder := filepath.ToSlash(filepath.Dir(current.RelativePath))
		if folder == "." {
			folder = ""
		}
		siblings := index.folders[folder]
		at := sort.Search(len(siblings), func(i int) bool { return siblings[i].Path >= filepath.ToSlash(current.RelativePath) })
		start := max(0, at-navigationFolderLimit/2)
		end := min(len(siblings), start+navigationFolderLimit)
		if end-start < navigationFolderLimit {
			start = max(0, end-navigationFolderLimit)
		}
		for _, item := range siblings[start:end] {
			selected[item.Path] = item
		}
		if _, exists := selected[filepath.ToSlash(current.RelativePath)]; !exists {
			selected[filepath.ToSlash(current.RelativePath)] = navNote{Title: displayTitle(current), URL: publicURL(index.basePath, current.URL), Path: filepath.ToSlash(current.RelativePath)}
		}
	}
	items := make([]navNote, 0, len(selected))
	for _, item := range selected {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return strings.ToLower(items[i].Path) < strings.ToLower(items[j].Path) })
	for _, item := range items {
		insertNote(root, item.Path, item)
	}
	_ = sortFolder(root)
	if current != nil {
		setActive(root, publicURL(index.basePath, current.URL))
	}
	return root
}

func sortNotes(notes []*content.Note, sortBy string) {
	sort.SliceStable(notes, func(i, j int) bool {
		a, b := notes[i], notes[j]
		if sortBy == "title" {
			if strings.ToLower(displayTitle(a)) != strings.ToLower(displayTitle(b)) {
				return strings.ToLower(displayTitle(a)) < strings.ToLower(displayTitle(b))
			}
		}
		ap, bp := filepath.ToSlash(a.RelativePath), filepath.ToSlash(b.RelativePath)
		if strings.ToLower(ap) != strings.ToLower(bp) {
			return strings.ToLower(ap) < strings.ToLower(bp)
		}
		return ap < bp
	})
}

func generatedRoutes(cfg config.Config, notes []*content.Note) []generatedRoute {
	routes := []generatedRoute{{path: "404.html", owner: "generated not-found page"}, {path: filepath.Join("browse", "index.html"), owner: "generated browse page"}}
	pages := (len(notes) + browsePageSize - 1) / browsePageSize
	for page := 2; page <= pages; page++ {
		routes = append(routes, generatedRoute{path: filepath.Join("browse", "page", fmt.Sprint(page), "index.html"), owner: fmt.Sprintf("generated browse page %d", page)})
	}
	rootPage := false
	for _, note := range notes {
		out, err := routePath(note.URL)
		if err == nil && filepath.ToSlash(out) == "index.html" {
			rootPage = true
		}
		for _, tag := range note.Tags {
			route, err := routePath(tagURL(tag))
			if err == nil {
				routes = append(routes, generatedRoute{path: route, owner: "tag page #" + tag})
			}
		}
	}
	if !rootPage {
		routes = append(routes, generatedRoute{path: "index.html", owner: "generated homepage"})
	}
	if cfg.Navigation.Tags {
		routes = append(routes, generatedRoute{path: filepath.Join("tags", "index.html"), owner: "generated tag index"})
	}
	if cfg.Graph.Enabled && cfg.Graph.Global {
		routes = append(routes, generatedRoute{path: filepath.Join("graph", "index.html"), owner: "generated graph page"})
	}
	seen := make(map[string]bool, len(routes))
	unique := routes[:0]
	for _, route := range routes {
		key := strings.ToLower(filepath.ToSlash(filepath.Clean(route.path)))
		if !seen[key] {
			seen[key] = true
			unique = append(unique, route)
		}
	}
	return unique
}

func claimRoute(routes map[string]string, path, owner string) error {
	key := strings.ToLower(filepath.ToSlash(filepath.Clean(path)))
	if previous, exists := routes[key]; exists {
		return fmt.Errorf("render: output route %q is claimed by both %s and %s", filepath.ToSlash(path), previous, owner)
	}
	for existing, previous := range routes {
		if strings.HasPrefix(key, existing+"/") {
			return fmt.Errorf("render: output route %q for %s is inside file route %q from %s", filepath.ToSlash(path), owner, existing, previous)
		}
		if strings.HasPrefix(existing, key+"/") {
			return fmt.Errorf("render: output file route %q for %s would contain route %q from %s", filepath.ToSlash(path), owner, existing, previous)
		}
	}
	routes[key] = owner
	return nil
}

func loadPageTemplate(cfg config.Config) (*template.Template, error) {
	if cfg.Theme.Directory == "" {
		return pageTemplate, nil
	}
	path := filepath.Join(cfg.Theme.Directory, "templates", "page.html")
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return pageTemplate, nil
	}
	if err != nil {
		return nil, fmt.Errorf("render: inspect template override %q: %w", path, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("render: template override %q is a directory", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("render: read template override %q: %w", path, err)
	}
	parsed, err := template.New("page").Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("render: parse template override %q: %w", path, err)
	}
	return parsed, nil
}

func publishThemeAssets(output string, cfg config.Config) (map[string]string, error) {
	basePath := cfg.BasePath()
	names := []string{"site.css", "site.js"}
	if cfg.Search.Enabled {
		names = append(names, "search.js")
	}
	if cfg.Graph.Enabled {
		names = append(names, "graph.js")
	}
	if cfg.Markdown.Mermaid || cfg.Markdown.Math {
		names = append(names, "diagrams.js")
	}
	if cfg.Markdown.Math {
		names = append(names, "katex.min.css")
	}
	result := make(map[string]string, len(names))
	for _, name := range names {
		data, err := fs.ReadFile(assets, "assets/"+name)
		if err != nil {
			return nil, fmt.Errorf("render: read embedded %s: %w", name, err)
		}
		fingerprinted := fingerprint(name, data)
		if err := writeFile(filepath.Join(output, "assets", fingerprinted), data); err != nil {
			return nil, fmt.Errorf("render: write %s: %w", name, err)
		}
		result[name] = joinURL(basePath, "assets/"+fingerprinted)
	}
	if cfg.Markdown.Math {
		if err := fs.WalkDir(assets, "assets/fonts", func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(entry.Name()), ".woff") && !strings.HasSuffix(strings.ToLower(entry.Name()), ".woff2") {
				return nil
			}
			data, err := fs.ReadFile(assets, path)
			if err != nil {
				return err
			}
			return writeFile(filepath.Join(output, "assets", "fonts", entry.Name()), data)
		}); err != nil {
			return nil, fmt.Errorf("render: copy math fonts: %w", err)
		}
	}
	customPath := cfg.Theme.CustomCSS
	if customPath == "" && cfg.Theme.Directory != "" {
		candidate := filepath.Join(cfg.Theme.Directory, "custom.css")
		if _, err := os.Stat(candidate); err == nil {
			customPath = candidate
		} else if !os.IsNotExist(err) {
			return nil, fmt.Errorf("render: inspect custom theme CSS %q: %w", candidate, err)
		}
	}
	if customPath != "" {
		data, err := os.ReadFile(customPath)
		if err != nil {
			return nil, fmt.Errorf("render: read custom CSS %q: %w", customPath, err)
		}
		name := fingerprint("custom.css", data)
		if err := writeFile(filepath.Join(output, "assets", name), data); err != nil {
			return nil, fmt.Errorf("render: write custom CSS: %w", err)
		}
		result["custom.css"] = joinURL(basePath, "assets/"+name)
	}
	return result, nil
}

func canonicalURL(cfg config.Config, pageURL string, noIndex bool) string {
	if cfg.Site.BaseURL == "" || noIndex {
		return ""
	}
	parsed, err := url.Parse(cfg.Site.BaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	origin := parsed.Scheme + "://" + parsed.Host
	if !strings.HasPrefix(pageURL, "/") {
		pageURL = "/" + pageURL
	}
	return origin + pageURL
}

func writePreview(output, route string, note *content.Note) error {
	excerpt := strings.Join(strings.Fields(note.Text), " ")
	if len(excerpt) > 260 {
		end := 260
		for end > 0 && end < len(excerpt) && excerpt[end]&0xc0 == 0x80 {
			end--
		}
		excerpt = strings.TrimSpace(excerpt[:end]) + "…"
	}
	data, err := json.Marshal(struct {
		Title   string `json:"title"`
		Excerpt string `json:"excerpt"`
	}{displayTitle(note), excerpt})
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(output, filepath.Dir(filepath.FromSlash(route)), "preview.json"), data)
}

func archiveItem(cfg config.Config, note *content.Note, withTagLabels bool) navNote {
	folder := filepath.ToSlash(filepath.Dir(note.RelativePath))
	if folder == "." {
		folder = ""
	}
	item := navNote{
		Title: displayTitle(note), URL: publicURL(cfg.BasePath(), note.URL),
		Description: note.Description, Folder: folder, TagNames: strings.Join(note.Tags, "|"),
	}
	if withTagLabels {
		for _, tag := range note.Tags {
			item.TagLabels = append(item.TagLabels, tagLabel{Name: tag, URL: publicURL(cfg.BasePath(), contentTagURL(tag))})
		}
	}
	return item
}

func writeBrowsePages(output string, cfg config.Config, pageTmpl *template.Template, themeAssets map[string]string, notes []*content.Note, searchURL, graphURL string, nav *navigationIndex) error {
	pageCount := max(1, (len(notes)+browsePageSize-1)/browsePageSize)
	for page := 1; page <= pageCount; page++ {
		start := (page - 1) * browsePageSize
		end := min(len(notes), start+browsePageSize)
		items := make([]navNote, 0, end-start)
		for _, note := range notes[start:end] {
			item := archiveItem(cfg, note, true)
			item.Path = filepath.ToSlash(note.RelativePath)
			items = append(items, item)
		}
		route := "/browse/"
		out := filepath.Join("browse", "index.html")
		if page > 1 {
			route = fmt.Sprintf("/browse/page/%d/", page)
			out = filepath.Join("browse", "page", fmt.Sprint(page), "index.html")
		}
		data := makePage(cfg, nav.tree(nil), &content.Note{Title: "Browse notes"}, publicURL(cfg.BasePath(), route), themeAssets, searchURL, graphURL, "", nil, true, false, false, page, pageCount)
		data.Breadcrumbs = []crumb{{Name: "Browse"}}
		if len(notes) == 0 {
			data.ArchiveDescription = "There are no published notes yet."
		} else {
			data.ArchiveDescription = fmt.Sprintf("Published notes %d–%d of %d.", start+1, end, len(notes))
		}
		data.ArchiveItems = items
		if page > 1 {
			if page == 2 {
				data.PreviousPageURL = publicURL(cfg.BasePath(), "/browse/")
			} else {
				data.PreviousPageURL = publicURL(cfg.BasePath(), fmt.Sprintf("/browse/page/%d/", page-1))
			}
		}
		if page < pageCount {
			data.NextPageURL = publicURL(cfg.BasePath(), fmt.Sprintf("/browse/page/%d/", page+1))
		}
		data.CanonicalURL = canonicalURL(cfg, data.URL, data.NoIndex)
		if err := renderAt(output, out, data, pageTmpl); err != nil {
			return fmt.Errorf("render browse page %d: %w", page, err)
		}
	}
	return nil
}

func writeTagPages(output string, cfg config.Config, pageTmpl *template.Template, themeAssets map[string]string, notes []*content.Note, searchURL, graphURL string, nav *navigationIndex) error {
	tagNotes := make(map[string][]*content.Note)
	tagNames := make(map[string]string)
	for _, note := range notes {
		seen := map[string]bool{}
		for _, tag := range note.Tags {
			route := tagURL(tag)
			key := strings.ToLower(route)
			if seen[key] {
				continue
			}
			seen[key] = true
			tagNotes[route] = append(tagNotes[route], note)
			if tagNames[route] == "" {
				tagNames[route] = tag
			}
		}
	}
	tags := make([]string, 0, len(tagNotes))
	entries := make([]tagEntry, 0, len(tagNotes))
	for route, tagged := range tagNotes {
		tags = append(tags, route)
		count := len(tagged)
		countLabel := fmt.Sprintf("%d notes", count)
		if count == 1 {
			countLabel = "1 note"
		}
		entries = append(entries, tagEntry{Name: tagNames[route], URL: publicURL(cfg.BasePath(), route), Count: count, CountLabel: countLabel})
	}
	sort.Strings(tags)
	sort.Slice(entries, func(i, j int) bool { return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name) })
	if cfg.Navigation.Tags {
		data := makePage(cfg, nav.tree(nil), &content.Note{Title: "Tags"}, publicURL(cfg.BasePath(), "/tags/"), themeAssets, searchURL, graphURL, "", nil, true, false, false, 1, 1)
		data.Breadcrumbs = []crumb{{Name: "Tags"}}
		data.ArchiveDescription = fmt.Sprintf("Browse %d tags across published notes.", len(entries))
		data.TagEntries = entries
		data.CanonicalURL = canonicalURL(cfg, data.URL, data.NoIndex)
		if err := renderAt(output, filepath.Join("tags", "index.html"), data, pageTmpl); err != nil {
			return fmt.Errorf("render tag index: %w", err)
		}
	}
	for _, route := range tags {
		name := tagNames[route]
		data := makePage(cfg, nav.tree(nil), &content.Note{Title: "#" + name, Tags: []string{name}}, publicURL(cfg.BasePath(), route), themeAssets, searchURL, graphURL, "", nil, true, true, false, 1, 1)
		data.Breadcrumbs = []crumb{{Name: "Tags", URL: publicURL(cfg.BasePath(), "/tags/")}, {Name: "#" + name}}
		count := len(tagNotes[route])
		noteLabel := "notes"
		if count == 1 {
			noteLabel = "note"
		}
		data.ArchiveDescription = fmt.Sprintf("%d published %s tagged #%s.", count, noteLabel, name)
		for _, note := range tagNotes[route] {
			folder := filepath.ToSlash(filepath.Dir(note.RelativePath))
			if folder == "." {
				folder = ""
			}
			data.ArchiveItems = append(data.ArchiveItems, archiveItem(cfg, note, false))
		}
		data.CanonicalURL = canonicalURL(cfg, data.URL, data.NoIndex)
		out, err := routePath(route)
		if err != nil {
			return fmt.Errorf("render: unsafe tag route %q: %w", route, err)
		}
		if err := renderAt(output, out, data, pageTmpl); err != nil {
			return fmt.Errorf("render tag %q: %w", name, err)
		}
	}
	return nil
}

func tagURL(value string) string {
	parts := strings.Split(value, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(strings.ToLower(part))
	}
	return "/tags/" + strings.Join(parts, "/") + "/"
}

func tagSlugRoute(value string) string { return tagURL(value) }

func contentTagURL(value string) string { return tagSlugRoute(value) }

func graphFallbackNodes(graph graphData) []navNote {
	nodes := make([]navNote, 0, len(graph.Nodes))
	for _, node := range graph.Nodes {
		nodes = append(nodes, navNote{Title: node.Label, URL: node.URL, Path: node.Folder})
	}
	return nodes
}

func adjacentNotes(basePath string, notes []*content.Note, index int) (*navNote, *navNote) {
	var previous, next *navNote
	if index > 0 {
		note := notes[index-1]
		previous = &navNote{Title: displayTitle(note), URL: publicURL(basePath, note.URL), Path: filepath.ToSlash(note.RelativePath)}
	}
	if index+1 < len(notes) {
		note := notes[index+1]
		next = &navNote{Title: displayTitle(note), URL: publicURL(basePath, note.URL), Path: filepath.ToSlash(note.RelativePath)}
	}
	return previous, next
}

func relatedNotes(basePath string, note *content.Note, byURL, byPath map[string]*content.Note) []navNote {
	seen := map[string]bool{}
	var related []navNote
	for _, link := range append(append([]content.Link(nil), note.Links...), note.Backlinks...) {
		target := byPath[normalizePath(link.Target)]
		if target == nil {
			target = byURL[link.URL]
		}
		if target == nil || target == note || seen[target.RelativePath] {
			continue
		}
		seen[target.RelativePath] = true
		related = append(related, navNote{Title: displayTitle(target), URL: publicURL(basePath, target.URL), Path: filepath.ToSlash(target.RelativePath)})
		if len(related) >= 12 {
			break
		}
	}
	sort.Slice(related, func(i, j int) bool { return strings.ToLower(related[i].Title) < strings.ToLower(related[j].Title) })
	return related
}

func resolvedBacklinks(basePath string, note *content.Note, byURL map[string]*content.Note) []navNote {
	var backlinks []navNote
	seen := make(map[string]bool)
	for _, link := range note.Backlinks {
		// Content backlinks already carry BasePath. Keep the exact public URL,
		// and resolve only against the published registry.
		if source, ok := byURL[link.URL]; ok {
			key := normalizePath(source.RelativePath)
			if seen[key] {
				continue
			}
			seen[key] = true
			backlinks = append(backlinks, backlinkItem(source, link, link.URL))
		} else if source, ok := byURL[publicURL(basePath, link.URL)]; ok {
			key := normalizePath(source.RelativePath)
			if seen[key] {
				continue
			}
			seen[key] = true
			backlinks = append(backlinks, backlinkItem(source, link, publicURL(basePath, source.URL)))
		}
		if len(backlinks) == backlinkLimit {
			break
		}
	}
	sort.Slice(backlinks, func(i, j int) bool { return strings.ToLower(backlinks[i].Title) < strings.ToLower(backlinks[j].Title) })
	return backlinks
}

func backlinkItem(source *content.Note, link content.Link, targetURL string) navNote {
	context := strings.TrimSpace(link.Context)
	if context == "" {
		context = strings.TrimSpace(link.Heading)
	}
	if context != "" && len(context) > 160 {
		context = strings.TrimSpace(context[:160]) + "…"
	}
	if link.Heading != "" {
		for _, heading := range source.Headings {
			if heading.Text == link.Heading {
				targetURL += "#" + url.PathEscape(heading.ID)
				break
			}
		}
	}
	return navNote{Title: displayTitle(source), URL: targetURL, Path: filepath.ToSlash(source.RelativePath), Context: context}
}

func indexPointer(index int) *int { return &index }
