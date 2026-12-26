package renderer

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

//go:embed assets/*
var assets embed.FS

type navNote struct {
	Title, URL, Path, Context string
	Folder, TagNames          string
	Description               string
	TagLabels                 []tagLabel
	Active                    bool
}
type navFolder struct {
	Name     string
	Key      string
	Folders  []*navFolder
	Groups   []*navFolder
	Notes    []navNote
	Open     bool
	Count    int
	children map[string]*navFolder
}
type crumb struct {
	Name, URL string
	Notes     []navNote
	Current   bool
}
type tagLabel struct{ Name, URL string }
type tagEntry struct {
	Name, URL, CountLabel string
	Count                 int
}
type pageData struct {
	SiteTitle, SiteDescription, Language                                                       string
	Author, Title, Description, URL, HomeURL                                                   string
	BasePath, BrowseURL, TagsURL, GraphPageURL                                                 string
	Created, Updated                                                                           string
	CreatedAt, UpdatedAt                                                                       string
	CreatedDatetime, UpdatedDatetime                                                           string
	CreatedDisplay, UpdatedDisplay                                                             string
	HTML                                                                                       template.HTML
	Tags                                                                                       []string
	TagLabels                                                                                  []tagLabel
	TagEntries                                                                                 []tagEntry
	Headings                                                                                   []content.Heading
	Backlinks, Related, BrowseItems, ArchiveItems                                              []navNote
	GraphNodes                                                                                 []navNote
	Previous, Next                                                                             *navNote
	Breadcrumbs                                                                                []crumb
	Explorer                                                                                   *navFolder
	HomeNotes                                                                                  []navNote
	CSSURL, JSURL, SearchJSURL, GraphJSURL, DiagramJSURL, CustomCSSURL, MathCSSURL, FaviconURL string
	SearchURL, GraphURL, LocalGraphURL, PreviewBase, CanonicalURL                              string
	SearchFuzzy                                                                                bool
	ArchiveHeading, ArchiveDescription                                                         string
	PreviousPageURL, NextPageURL                                                               string
	Appearance, Typography                                                                     string
	AccentColor, ContentWidth                                                                  string
	ReadingMinutes                                                                             int
	ShowNoteList, ArchivePage, TagPage, GraphPage                                              bool
	ArticlePage                                                                                bool
	ShowAuthor, ShowTags, ShowReadingTime                                                      bool
	ExplorerEnabled, BreadcrumbsEnabled, TOCEnabled                                            bool
	SearchEnabled, GraphEnabled, PreviewEnabled, CopyCodeEnabled                               bool
	MermaidEnabled, MathEnabled, GraphHasNodes                                                 bool
	NoIndex, ShowPreviousNext, ShowRelated, ShowBacklinks                                      bool
	PageNumber, PageCount                                                                      int
}

var pageTemplate = template.Must(template.New("page").Funcs(template.FuncMap{}).Parse(`<!doctype html>
<html lang="{{.Language}}" data-theme="{{.Appearance}}" data-typography="{{.Typography}}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="color-scheme" content="light dark">
  <meta name="description" content="{{if .Description}}{{.Description}}{{else}}{{.SiteDescription}}{{end}}">
  {{if .Author}}<meta name="author" content="{{.Author}}">{{end}}
  {{if .NoIndex}}<meta name="robots" content="noindex,nofollow">{{end}}
  {{if .CanonicalURL}}<link rel="canonical" href="{{.CanonicalURL}}">{{end}}
  <meta property="og:type" content="{{if .ArticlePage}}article{{else}}website{{end}}">
  <meta property="og:title" content="{{.Title}}">
  <meta property="og:description" content="{{if .Description}}{{.Description}}{{else}}{{.SiteDescription}}{{end}}">
  {{if .CanonicalURL}}<meta property="og:url" content="{{.CanonicalURL}}">{{end}}
  {{if .FaviconURL}}<link rel="icon" href="{{.FaviconURL}}">{{end}}
  <title>{{.Title}} · {{.SiteTitle}}</title>
  <link rel="stylesheet" href="{{.CSSURL}}">
  {{if .MathCSSURL}}<link rel="stylesheet" href="{{.MathCSSURL}}">{{end}}
  {{if .CustomCSSURL}}<link rel="stylesheet" href="{{.CustomCSSURL}}">{{end}}
  <style>:root{--configured-accent:{{.AccentColor}};--reading-width:{{.ContentWidth}}}</style>
  <script>try{var t=localStorage.getItem("vaw-theme");if(t==="light"||t==="dark"){document.documentElement.dataset.theme=t;}else if(document.documentElement.dataset.theme!=="light"&&document.documentElement.dataset.theme!=="dark"){document.documentElement.dataset.theme=matchMedia("(prefers-color-scheme: dark)").matches?"dark":"light";}}catch(e){}</script>
</head>
<body data-base-path="{{.BasePath}}" data-current-url="{{.URL}}" data-search-index="{{.SearchURL}}" data-search-script="{{.SearchJSURL}}" data-search-fuzzy="{{.SearchFuzzy}}" data-graph-script="{{.GraphJSURL}}" data-diagram-script="{{.DiagramJSURL}}" data-mermaid="{{.MermaidEnabled}}" data-math="{{.MathEnabled}}" data-preview-enabled="{{.PreviewEnabled}}" data-copy-code="{{.CopyCodeEnabled}}" data-link-preview="{{.PreviewEnabled}}" data-browse-url="{{.BrowseURL}}" data-tags-url="{{.TagsURL}}" data-graph-page-url="{{.GraphPageURL}}">
  <a class="skip-link" href="#main">Skip to content</a>
  <header class="topbar{{if .ExplorerEnabled}} has-explorer{{end}}">
    <div class="brand-area">
      {{if .ExplorerEnabled}}<button class="icon-button menu-toggle" type="button" aria-label="Open note explorer" aria-expanded="false" aria-controls="explorer"><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><path d="M4 6h16M4 12h16M4 18h16"/></svg></button>{{end}}
      <a class="brand" href="{{.HomeURL}}"><svg class="brand-mark" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"><path d="m12 2 9 5v10l-9 5-9-5V7Z"/><path d="m7 9 5 3 5-3M12 12v6"/></svg><span>{{.SiteTitle}}</span></a>
    </div>
    <div class="header-main">
    {{if .SearchEnabled}}<button class="search-open" type="button" title="Search published notes" aria-keyshortcuts="Meta+k Control+k"><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 4 4"/></svg><span class="search-trigger-label">Search</span><kbd aria-hidden="true">⌘ K</kbd></button>{{end}}
    <div class="topbar-spacer"></div>
    <nav class="site-links" aria-label="Site navigation">
      <a href="{{.BrowseURL}}" aria-keyshortcuts="Meta+1 Control+1"{{if and .ArchivePage (not .TagPage) (ne .URL .TagsURL)}} aria-current="page"{{end}}>Browse</a>
      {{if .ShowTags}}<a href="{{.TagsURL}}" aria-keyshortcuts="Meta+3 Control+3"{{if or .TagPage (eq .URL .TagsURL)}} aria-current="page"{{end}}>Tags</a>{{end}}
      {{if .GraphEnabled}}<a href="{{.GraphPageURL}}" aria-keyshortcuts="Meta+2 Control+2"{{if .GraphPage}} aria-current="page"{{end}}>Graph</a>{{end}}
    </nav>
    {{if .ArticlePage}}<button class="icon-button reading-menu-trigger js-only" type="button" title="Reading preferences" aria-label="Reading preferences" aria-haspopup="true" aria-expanded="false" aria-controls="reading-tools"><span aria-hidden="true">Aa</span></button>{{end}}
    <button class="icon-button theme-toggle" type="button" aria-label="Switch color theme" title="Switch color theme"><span aria-hidden="true">◐</span></button>
    </div>
    {{if .ArticlePage}}<div class="reading-progress" aria-hidden="true"><span class="reading-progress-bar" data-reading-progress></span></div>{{end}}
  </header>
  {{if .ArticlePage}}<div id="reading-tools" class="reading-tools" popover="auto" role="group" aria-label="Reading preferences">
    <div class="reading-size-row" role="group" aria-label="Text size">
      <span>Text size</span>
      <div class="reading-size-buttons">
        <button type="button" data-reading-scale="down" aria-label="Decrease text size">A−</button>
        <button type="button" data-reading-scale="up" aria-label="Increase text size">A+</button>
      </div>
    </div>
    <button class="icon-button wrap-code-toggle" type="button" aria-label="Toggle code wrapping" title="Wrap code" aria-pressed="false"><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h16M4 10h10a3 3 0 0 1 3 3v1m0 0-3-3m3 3 3-3M4 18h16"/></svg><span>Wrap code</span></button>
    <button class="icon-button reader-mode-toggle" type="button" aria-label="Toggle reader mode" title="Reader mode" aria-pressed="false"><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 7v14m0-14C9.5 4.8 6.2 4 3 4v14c3.2 0 6.5.8 9 3m0-14c2.5-2.2 5.8-3 9-3v14c-3.2 0-6.5.8-9 3"/></svg><span>Reader mode</span></button>
  </div>{{end}}
  {{if not .ExplorerEnabled}}<nav class="mobile-standalone-links" aria-label="Site navigation on small screens"><a href="{{.BrowseURL}}"{{if and .ArchivePage (not .TagPage) (ne .URL .TagsURL)}} aria-current="page"{{end}}>Browse</a>{{if .ShowTags}}<a href="{{.TagsURL}}"{{if or .TagPage (eq .URL .TagsURL)}} aria-current="page"{{end}}>Tags</a>{{end}}{{if .GraphEnabled}}<a href="{{.GraphPageURL}}"{{if .GraphPage}} aria-current="page"{{end}}>Graph</a>{{end}}</nav>{{end}}
  <div class="page-grid{{if and (not .ArticlePage) (not .ArchivePage) (not .GraphPage)}} no-context-layout{{end}}">
    {{if .ExplorerEnabled}}<aside id="explorer" class="explorer" aria-label="Note explorer">
      <div class="panel-heading"><span>Notebook</span>{{if .Explorer}}<span class="quiet">{{.Explorer.Count}} {{if eq .Explorer.Count 1}}note{{else}}notes{{end}}</span>{{end}}</div>
      <nav class="file-tree" aria-label="Notes">
        {{if .Explorer}}{{template "folder" .Explorer}}{{else}}<p class="quiet empty">No published notes yet.</p>{{end}}
      </nav>
      <a class="browse-link" href="{{.BrowseURL}}">Browse all notes →</a>
      <nav class="mobile-site-links" aria-label="More site pages"><a href="{{.BrowseURL}}">Browse</a>{{if .ShowTags}}<a href="{{.TagsURL}}">Tags</a>{{end}}{{if .GraphEnabled}}<a href="{{.GraphPageURL}}">Graph</a>{{end}}</nav>
    </aside>{{end}}
    <main id="main" class="article-column{{if not .ExplorerEnabled}} no-explorer{{end}}{{if .GraphPage}} graph-workspace{{end}}{{if .ArchivePage}} directory-page{{end}}" tabindex="-1">
      <article>
        {{if and .TOCEnabled .Headings}}<details class="mobile-toc"><summary>On this page</summary><nav class="toc" aria-label="On this page">{{template "outline" .Headings}}</nav></details>{{end}}
        {{if and .BreadcrumbsEnabled .Breadcrumbs}}<nav class="breadcrumbs" aria-label="Breadcrumb">
          <a href="{{.HomeURL}}">Home</a>{{range $i, $c := .Breadcrumbs}}<span aria-hidden="true">/</span>{{if $c.Current}}<details class="breadcrumb-folder" aria-current="page"><summary>{{$c.Name}}</summary>{{if $c.Notes}}<nav class="breadcrumb-folder-menu" aria-label="{{$c.Name}} notes">{{range $c.Notes}}<a href="{{.URL}}" title="{{.Title}}"{{if .Active}} aria-current="page"{{end}}>{{.Title}}</a>{{end}}</nav>{{end}}</details>{{else if $c.URL}}<a href="{{$c.URL}}">{{$c.Name}}</a>{{else if $c.Notes}}<details class="breadcrumb-folder"><summary>{{$c.Name}}</summary><nav class="breadcrumb-folder-menu" aria-label="{{$c.Name}} notes">{{range $c.Notes}}<a href="{{.URL}}" title="{{.Title}}"{{if .Active}} aria-current="page"{{end}}>{{.Title}}</a>{{end}}</nav></details>{{else}}<span>{{$c.Name}}</span>{{end}}{{end}}
        </nav>{{end}}
        <header class="article-header">
          <h1>{{.Title}}</h1>
          {{if .Description}}<p class="description">{{.Description}}</p>{{end}}
          {{if or (and .ShowTags .Tags) (and .ShowReadingTime (gt .ReadingMinutes 0)) .Created .Updated .Author}}<div class="metadata">
            {{if or (and .ShowReadingTime (gt .ReadingMinutes 0)) .Updated}}<span class="meta-times">{{if and .ShowReadingTime (gt .ReadingMinutes 0)}}{{.ReadingMinutes}} min read{{end}}{{if and .ShowReadingTime (gt .ReadingMinutes 0) .Updated}} · {{end}}{{if .Updated}}Last updated <time datetime="{{.UpdatedDatetime}}">{{.UpdatedDisplay}}</time>{{end}}</span>{{end}}
            {{if .Created}}<span class="meta-created">Created <time datetime="{{.CreatedDatetime}}">{{.CreatedDisplay}}</time></span>{{end}}
            {{if and .ShowTags .TagLabels}}<span class="metadata-tags">{{range .TagLabels}}<a class="tag" href="{{.URL}}">#{{.Name}}</a>{{end}}</span>{{end}}
            {{if .Author}}<span class="meta-author">By {{.Author}}</span>{{end}}
          </div>{{end}}
        </header>
        {{if .GraphPage}}
          <section class="graph-page">
            {{if .GraphHasNodes}}<div class="graph-toolbar js-only">
              <label>Find note <input type="search" data-graph-search autocomplete="off"></label>
              <label>Tag <select data-graph-tag><option value="">All tags</option></select></label>
              <label>Folder <select data-graph-folder><option value="">All folders</option></select></label>
              <button type="button" data-graph-zoom="out" aria-label="Zoom out" title="Zoom out">−</button><button type="button" data-graph-zoom="in" aria-label="Zoom in" title="Zoom in">+</button><button class="graph-icon-button" type="button" data-graph-reset aria-label="Reset graph" title="Reset graph"><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 2.64-6.36L3 8"/><path d="M3 3v5h5"/></svg></button>
            </div>
            <div class="graph-stage" data-graph-url="{{.GraphURL}}"><canvas class="graph-canvas" role="img" aria-label="Interactive graph of published note relationships"></canvas><p class="graph-status" role="status">Enable JavaScript to explore note relationships.</p><p class="graph-selection" data-graph-selected aria-live="polite">Select a node to inspect its connections.</p><aside class="graph-inspector" data-graph-inspector aria-label="Selected note" hidden></aside></div>
            <details class="graph-fallback" open><summary>Browse graph notes</summary><ul>{{range .GraphNodes}}<li><a href="{{.URL}}">{{.Title}}</a></li>{{end}}</ul></details>{{else}}<p>No published notes are available in this graph.</p>{{end}}
          </section>
        {{else if .ArchivePage}}
          <section class="archive-list">
            {{if .ArchiveDescription}}<p class="archive-description">{{.ArchiveDescription}}</p>{{end}}
            {{if .TagEntries}}<ul class="tag-index" aria-label="Tags">{{range .TagEntries}}<li><a href="{{.URL}}">#{{.Name}}</a><span>{{.CountLabel}}</span></li>{{end}}</ul>{{end}}
            {{if .ArchiveItems}}<ul class="archive-items" aria-label="Published notes">{{range .ArchiveItems}}<li data-folder="{{.Folder}}" data-tags="{{.TagNames}}"><a class="archive-title" href="{{.URL}}">{{.Title}}</a>{{if .Description}}<p class="archive-summary">{{.Description}}</p>{{end}}{{if or .Folder .TagLabels}}<p class="archive-meta">{{if .Folder}}<span class="archive-folder">{{.Folder}}</span>{{end}}{{range .TagLabels}}<a class="archive-tag" href="{{.URL}}">#{{.Name}}</a>{{end}}</p>{{end}}</li>{{end}}</ul>{{else if not .TagEntries}}<p class="empty-state">No notes are available here yet.</p>{{end}}
            {{if or .PreviousPageURL .NextPageURL}}<nav class="pagination" aria-label="Browse pages">{{if .PreviousPageURL}}<a href="{{.PreviousPageURL}}">← Previous</a>{{end}}<span>Page {{.PageNumber}} of {{.PageCount}}</span>{{if .NextPageURL}}<a href="{{.NextPageURL}}">Next →</a>{{end}}</nav>{{end}}
          </section>
        {{else}}
          <div class="prose">{{.HTML}}</div>
        {{end}}
        {{if .ShowNoteList}}<section class="home-notes"><h2>Notes</h2><ul>{{range .HomeNotes}}<li><a href="{{.URL}}">{{.Title}}</a></li>{{end}}</ul></section>{{end}}
        {{if .ShowPreviousNext}}<nav class="previous-next" aria-label="Note sequence">{{if .Previous}}<a class="previous-note" href="{{.Previous.URL}}"><span>Previous</span><strong>{{.Previous.Title}}</strong></a>{{end}}{{if .Next}}<a class="next-note" href="{{.Next.URL}}"><span>Next</span><strong>{{.Next.Title}}</strong></a>{{end}}</nav>{{end}}
        {{if or (and .ShowRelated .Related) (and .ShowBacklinks .Backlinks) .LocalGraphURL}}<details class="mobile-context"><summary>Linked notes</summary>{{if .LocalGraphURL}}<button class="graph-popup-open" type="button" aria-haspopup="dialog" aria-controls="graph-dialog">Explore graph</button>{{end}}{{if and .ShowRelated .Related}}<h2>Related notes</h2><ul>{{range .Related}}<li><a href="{{.URL}}">{{.Title}}</a></li>{{end}}</ul>{{end}}{{if and .ShowBacklinks .Backlinks}}<h2>Linked from</h2><ul>{{range .Backlinks}}<li><a href="{{.URL}}">{{.Title}}</a>{{if .Context}}<br><small>{{.Context}}</small>{{end}}</li>{{end}}</ul>{{end}}</details>{{end}}
      </article>
    </main>
    {{if .ArticlePage}}<aside class="context-panel" aria-label="Page outline and backlinks">
      {{if and .TOCEnabled .Headings}}<section class="context-section page-outline"><h2>On this page</h2><nav class="toc" aria-label="On this page">{{template "outline" .Headings}}</nav></section>{{end}}

      {{if and .ShowRelated .Related}}<section class="context-section related-notes"><h2>Related notes</h2><ul>{{range .Related}}<li><a href="{{.URL}}">{{.Title}}</a></li>{{end}}</ul></section>{{end}}
      {{if .LocalGraphURL}}<section class="context-section local-graph" data-graph-url="{{.LocalGraphURL}}" data-current-url="{{.URL}}"><div class="local-graph-heading"><h2>Explore graph</h2></div><div class="local-graph-stage"><canvas class="graph-canvas" role="img" aria-label="Local note relationships"></canvas><button class="graph-popup-open graph-popup-open-stage js-only" type="button" aria-label="Open graph fullscreen" title="Open graph fullscreen" aria-haspopup="dialog" aria-controls="graph-dialog"><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 3H5a2 2 0 0 0-2 2v3m13-5h3a2 2 0 0 1 2 2v3M3 16v3a2 2 0 0 0 2 2h3m13-5v3a2 2 0 0 1-2 2h-3"/></svg></button></div><p class="graph-status" role="status">Enable JavaScript to explore nearby notes.</p><p class="graph-selection" data-graph-selected aria-live="polite"></p><a class="graph-open-link" data-graph-open hidden>Open note</a></section>{{end}}
      {{if and .ShowBacklinks .Backlinks}}<section class="context-section backlinks"><h2>Linked from</h2><ul>{{range .Backlinks}}<li><a href="{{.URL}}">{{.Title}}</a>{{if .Context}}<br><small>{{.Context}}</small>{{end}}</li>{{end}}</ul></section>{{end}}
    </aside>{{end}}
  </div>
  <footer class="site-footer"><span>Powered by <a href="https://github.com/aancw/vaw">vaw</a></span></footer>
  {{if .SearchEnabled}}<dialog id="search-dialog" class="search-dialog" aria-label="Search published notes"><form method="dialog" class="search-form"><label for="search-input">Search notes</label><input id="search-input" type="search" autocomplete="off" aria-controls="search-results" aria-activedescendant=""><button type="submit" class="search-close" aria-label="Close search">Esc</button></form><p id="search-status" role="status" aria-live="polite">Search is ready.</p><ol id="search-results" role="listbox" aria-label="Search results"></ol><p class="search-shortcuts">↑ ↓ move · Enter open · Esc close · <kbd>Ctrl/⌘ 1</kbd> Browse · <kbd>Ctrl/⌘ 2</kbd> Graph · <kbd>Ctrl/⌘ 3</kbd> Tags</p></dialog>{{end}}
  {{if and .ArticlePage .LocalGraphURL}}<dialog id="graph-dialog" class="graph-dialog" aria-labelledby="graph-dialog-title"><header class="graph-dialog-header"><h2 id="graph-dialog-title">Explore graph</h2><form method="dialog"><button class="graph-dialog-close graph-icon-button" type="submit" aria-label="Close graph" title="Close graph" autofocus><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m18 6-12 12M6 6l12 12"/></svg></button></form></header><div class="graph-popup-stage" data-graph-url="{{.LocalGraphURL}}"><div class="graph-toolbar"><button type="button" data-graph-zoom="out" aria-label="Zoom out" title="Zoom out">−</button><button type="button" data-graph-zoom="in" aria-label="Zoom in" title="Zoom in">+</button><button class="graph-icon-button" type="button" data-graph-reset aria-label="Reset graph" title="Reset graph"><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 2.64-6.36L3 8"/><path d="M3 3v5h5"/></svg></button></div><div class="graph-popup-canvas-wrapper"><canvas class="graph-canvas" role="img" aria-label="Interactive note relationships"></canvas></div><p class="graph-status" role="status">Open the graph to explore note relationships.</p><p class="graph-selection" data-graph-selected aria-live="polite"></p><a class="graph-open-link" data-graph-open hidden>Open note</a></div></dialog>{{end}}
  <script src="{{.JSURL}}" defer></script>
</body>
</html>{{define "outline"}}{{$deep := false}}{{range .}}{{if le .Level 3}}<a class="level-{{.Level}}" href="#{{.ID}}">{{.Text}}</a>{{else}}{{$deep = true}}{{end}}{{end}}{{if $deep}}<details class="toc-deeper"><summary>More headings</summary>{{range .}}{{if gt .Level 3}}<a class="level-{{.Level}}" href="#{{.ID}}">{{.Text}}</a>{{end}}{{end}}</details>{{end}}{{end}}{{define "folder"}}<ul class="tree-list">{{range .Groups}}<li class="navigation-group"><details data-folder-key="{{.Key}}"{{if .Open}} open{{end}}><summary><span class="folder-name">{{.Name}}</span></summary>{{template "folder" .}}</details></li>{{end}}{{range .Folders}}<li><details data-folder-key="{{.Key}}"{{if .Open}} open{{end}}><summary title="{{.Name}}"><span class="folder-name">{{.Name}}</span>{{if .Count}}<span class="tree-count" aria-label="{{.Count}} {{if eq .Count 1}}note{{else}}notes{{end}}">{{.Count}}</span>{{end}}</summary>{{template "folder" .}}</details></li>{{end}}{{range .Notes}}<li><a class="note-link{{if .Active}} active{{end}}" href="{{.URL}}" title="{{.Title}}"{{if .Active}} aria-current="page"{{end}}>{{.Title}}</a></li>{{end}}</ul>{{end}}`))

// Render writes one static HTML document for each public note plus a static 404 page.
// The caller is responsible for rendering into a staged output directory and swapping
// it into place only after the complete build succeeds.
// RenderOptions lets the builder reuse rendered pages from a previous build.
type RenderOptions struct {
	// CachePath, when set, loads a page manifest from this file and saves
	// the updated manifest back to it.
	CachePath string
	// PreviousOutput is the previous build's output directory.
	// Cached pages are copied from here. Empty disables reuse.
	PreviousOutput string
	// Stats, when set, receives page cache hit and miss counts.
	Stats *RenderStats
}

// RenderStats reports how many pages were copied from the previous build
// instead of re-rendered.
type RenderStats struct {
	PageHits   int
	PageMisses int
}

func RenderWithOptions(dir string, cfg config.Config, site *content.Site, opts RenderOptions) error {
	return render(dir, cfg, site, opts)
}

// Render writes one static HTML document for each public note plus a static 404 page.
// The caller is responsible for rendering into a staged output directory and swapping
// it into place only after the complete build succeeds.
func Render(dir string, cfg config.Config, site *content.Site) error {
	return render(dir, cfg, site, RenderOptions{})
}
func render(dir string, cfg config.Config, site *content.Site, opts RenderOptions) error {
	if site == nil {
		return fmt.Errorf("render: content site is nil")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("render: create output: %w", err)
	}
	pageTmpl, err := loadPageTemplate(cfg)
	if err != nil {
		return err
	}
	resourceURLs, err := publishThemeAssets(dir, cfg)
	if err != nil {
		return err
	}
	salt := pageInputs(cfg)
	cache := loadPageCache(opts.CachePath, opts.PreviousOutput)
	if cache != nil {
		defer func() {
			if opts.Stats != nil {
				opts.Stats.PageHits = cache.Hits
				opts.Stats.PageMisses = cache.Misses
			}
		}()
	}

	basePath := cfg.BasePath()
	notes := make([]*content.Note, 0, len(site.Notes))
	byPath := make(map[string]*content.Note, len(site.Notes))
	byURL := make(map[string]*content.Note, len(site.Notes))
	for _, note := range site.Notes {
		if note == nil {
			continue
		}
		if _, err := routePath(note.URL); err != nil {
			return fmt.Errorf("render: note %q has unsafe route: %w", note.RelativePath, err)
		}
		key := strings.ToLower(filepath.ToSlash(strings.Trim(note.RelativePath, "/")))
		if _, exists := byPath[key]; exists {
			return fmt.Errorf("render: duplicate note source path %q", note.RelativePath)
		}
		byPath[key] = note
		byURL[publicURL(basePath, note.URL)] = note
		notes = append(notes, note)
	}
	sortNotes(notes, cfg.Navigation.SortBy)
	notes = orderNavigation(notes, cfg.Navigation.Groups)
	navigation := newNavigationIndex(basePath, notes, cfg.Navigation.Groups...)

	routes := make(map[string]string, len(notes)+len(notes)/browsePageSize+16)
	for _, note := range notes {
		out, _ := routePath(note.URL)
		if err := claimRoute(routes, out, "note "+note.RelativePath); err != nil {
			return err
		}
	}
	rootPage := false
	for _, note := range notes {
		out, _ := routePath(note.URL)
		if filepath.ToSlash(out) == "index.html" {
			rootPage = true
			continue
		}
	}
	// Reserve every generated HTML route before writing anything, so a content
	// route can never shadow a tag, browse, graph, or not-found page.
	for _, route := range generatedRoutes(cfg, notes) {
		if err := claimRoute(routes, route.path, route.owner); err != nil {
			return err
		}
	}

	searchURL, err := writeSearchIndex(dir, basePath, cfg, notes)
	if err != nil {
		return err
	}
	graph := buildRelationshipGraph(basePath, notes, cfg.Graph.Tags)
	graphURL, localGraphURLs, err := writeGraphData(dir, basePath, cfg, notes, graph)
	if err != nil {
		return err
	}
	if err := runParallel(renderWorkers(cfg), []func() error{
		func() error {
			return writeTagPages(dir, cfg, pageTmpl, resourceURLs, notes, searchURL, graphURL, navigation, cache, salt)
		},
		func() error {
			return writeBrowsePages(dir, cfg, pageTmpl, resourceURLs, notes, searchURL, graphURL, navigation, cache, salt)
		},
		func() error {
			if !cfg.Graph.Enabled || !cfg.Graph.Global {
				return nil
			}
			data := makePage(cfg, navigation.tree(nil), &content.Note{Title: "Note graph"}, publicURL(basePath, "/graph/"), resourceURLs, searchURL, graphURL, "", nil, false, false, true, 1, 1)
			data.Breadcrumbs = []crumb{{Name: "Graph"}}
			data.GraphPage = true
			data.ExplorerEnabled = false
			graphView := graph.publicGraph(cfg.Graph.MaxNodes)
			data.GraphNodes = graphFallbackNodes(graphView)
			data.GraphHasNodes = len(graphView.Nodes) > 0
			if err := renderPage(dir, "graph/index.html", data, pageTmpl, cache, salt+pageFingerprint(data)); err != nil {
				return fmt.Errorf("render graph page: %w", err)
			}
			return nil
		},
	}); err != nil {
		return err
	}
	sequences := make(map[string][]*content.Note)
	sequenceIndexes := make(map[*content.Note]int)
	if len(cfg.Navigation.Groups) == 0 {
		for _, note := range notes {
			folder := filepath.Dir(note.RelativePath)
			sequenceIndexes[note] = len(sequences[folder])
			sequences[folder] = append(sequences[folder], note)
		}
	}
	noteJobs := make([]func() error, len(notes))
	for index, note := range notes {
		index, note := index, note
		noteJobs[index] = func() error {
			out, _ := routePath(note.URL)
			pageURL := publicURL(basePath, note.URL)
			localGraphURL := localGraphURLs[index]
			data := makePage(cfg, navigation.tree(note), note, pageURL, resourceURLs, searchURL, graphURL, localGraphURL, indexPointer(index), false, false, false, 1, 1)
			sequence := notes
			sequenceIndex := index
			if len(cfg.Navigation.Groups) == 0 {
				// Without a curated order, keep the sequence inside the current folder.
				sequence = sequences[filepath.Dir(note.RelativePath)]
				sequenceIndex = sequenceIndexes[note]
			}
			data.Previous, data.Next = adjacentNotes(basePath, sequence, sequenceIndex)
			data.Related = relatedNotes(basePath, note, byURL, byPath)
			data.Backlinks = resolvedBacklinks(basePath, note, byURL)
			data.HTML = template.HTML(note.HTML)
			if err := renderPage(dir, out, data, pageTmpl, cache, salt+pageFingerprint(data)); err != nil {
				return fmt.Errorf("render %s: %w", note.RelativePath, err)
			}
			if err := writePreviewCached(dir, out, note, cache); err != nil {
				return fmt.Errorf("render preview for %s: %w", note.RelativePath, err)
			}
			return nil
		}
	}
	if err := runParallel(renderWorkers(cfg), noteJobs); err != nil {
		return err
	}
	if !rootPage {
		fallback := &content.Note{Title: cfg.Site.Title, Description: cfg.Site.Description}
		if len(notes) == 0 {
			fallback.HTML = `<p>No public notes have been published yet.</p>`
		} else {
			fallback.HTML = `<p>This site has no homepage note yet. Browse the published notes below.</p>`
		}
		data := makePage(cfg, navigation.tree(nil), fallback, basePath, resourceURLs, searchURL, graphURL, "", nil, false, false, false, 1, 1)
		data.ShowNoteList = len(notes) > 0
		for _, note := range notes[:min(12, len(notes))] {
			data.HomeNotes = append(data.HomeNotes, navNote{Title: displayTitle(note), URL: publicURL(basePath, note.URL), Path: filepath.ToSlash(note.RelativePath)})
		}
		if err := renderPage(dir, "index.html", data, pageTmpl, cache, salt+pageFingerprint(data)); err != nil {
			return fmt.Errorf("render homepage: %w", err)
		}
	}
	notFound := makePage(cfg, navigation.tree(nil), &content.Note{Title: "Page not found", HTML: `<p>The page you requested does not exist. Use the note explorer or browse published notes to continue.</p>`}, joinURL(basePath, "404.html"), resourceURLs, searchURL, graphURL, "", nil, false, false, false, 1, 1)
	notFound.NoIndex = true
	if err := renderPage(dir, "404.html", notFound, pageTmpl, cache, salt+pageFingerprint(notFound)); err != nil {
		return fmt.Errorf("render 404 page: %w", err)
	}
	if cache != nil {
		cache.save(opts.CachePath)
	}
	return nil
}

func makePage(cfg config.Config, root *navFolder, note *content.Note, pageURL string, assets map[string]string, searchURL, graphURL, localGraphURL string, index *int, archive, tagPage, graphPage bool, pageNumber, pageCount int) pageData {
	if note == nil {
		note = &content.Note{Title: cfg.Site.Title}
	}
	title := displayTitle(note)
	if strings.TrimSpace(note.Title) == "" {
		title = cfg.Site.Title
	}
	data := pageData{
		SiteTitle: cfg.Site.Title, SiteDescription: cfg.Site.Description,
		Language: defaultString(cfg.Site.Language, "en"),
		Author:   cfg.Site.Author, Title: title, Description: note.Description, URL: pageURL,
		Created: note.Created, Updated: note.Updated, CreatedAt: note.CreatedAt, UpdatedAt: note.UpdatedAt,
		HTML: template.HTML(note.HTML), Tags: append([]string(nil), note.Tags...), Headings: note.Headings,
		Explorer: root, CSSURL: assets["site.css"], JSURL: assets["site.js"], SearchJSURL: assets["search.js"],
		GraphJSURL: assets["graph.js"], DiagramJSURL: assets["diagrams.js"], CustomCSSURL: assets["custom.css"],
		MathCSSURL: assets["katex.min.css"], FaviconURL: cfg.Site.Favicon,
		Appearance: cfg.Theme.Appearance, Typography: cfg.Theme.Typography, AccentColor: cfg.Theme.AccentColor, ContentWidth: cfg.Theme.ContentWidth,
		HomeURL: cfg.BasePath(), BasePath: cfg.BasePath(), BrowseURL: publicURL(cfg.BasePath(), "/browse/"),
		TagsURL: publicURL(cfg.BasePath(), "/tags/"), GraphPageURL: publicURL(cfg.BasePath(), "/graph/"),
		SearchURL: searchURL, GraphURL: graphURL, LocalGraphURL: localGraphURL, SearchFuzzy: cfg.Search.Fuzzy,
		ShowAuthor: cfg.Site.Author != "", ShowTags: cfg.Navigation.Tags, ShowReadingTime: cfg.Features.ReadingTime,
		ExplorerEnabled: cfg.Navigation.Explorer, BreadcrumbsEnabled: cfg.Navigation.Breadcrumbs, TOCEnabled: cfg.Navigation.TableOfContents,
		SearchEnabled: cfg.Search.Enabled, GraphEnabled: cfg.Graph.Enabled && cfg.Graph.Global, PreviewEnabled: cfg.Features.LinkPreview,
		CopyCodeEnabled: cfg.Features.CopyCode, NoIndex: note.NoIndex || (cfg.Preview && !cfg.Deployment.PreviewIndexing),
		MermaidEnabled: cfg.Markdown.Mermaid, MathEnabled: cfg.Markdown.Math,
		ShowPreviousNext: index != nil, ShowRelated: true, ShowBacklinks: cfg.Features.Backlinks,
		ArchivePage: archive, TagPage: tagPage, GraphPage: graphPage, ArticlePage: index != nil, PageNumber: pageNumber, PageCount: pageCount,
	}
	data.CreatedDatetime, data.CreatedDisplay = displayMetadataDate(note.Created, note.CreatedAt)
	// Keep heading metadata intact for link resolution; the outline starts with
	// sections below the page title, including for custom template consumers.
	data.Headings = append([]content.Heading(nil), note.Headings...)
	if len(data.Headings) > 0 && data.Headings[0].Level == 1 && content.MatchesTitleHeading(title, data.Headings[0].Text) {
		data.Headings = data.Headings[1:]
	}
	data.UpdatedDatetime, data.UpdatedDisplay = displayMetadataDate(note.Updated, note.UpdatedAt)
	if cfg.Theme.Appearance != "system" && cfg.Theme.Appearance != "light" && cfg.Theme.Appearance != "dark" {
		data.Appearance = "system"
	}
	for _, tag := range note.Tags {
		data.TagLabels = append(data.TagLabels, tagLabel{Name: tag, URL: publicURL(cfg.BasePath(), contentTagURL(tag))})
	}
	if note.Words > 0 {
		data.ReadingMinutes = (note.Words + 219) / 220
		if data.ReadingMinutes == 0 {
			data.ReadingMinutes = 1
		}
	}
	data.GraphEnabled = cfg.Graph.Enabled && cfg.Graph.Global
	data.LocalGraphURL = localGraphURL
	if note.RelativePath != "" {
		data.CanonicalURL = canonicalURL(cfg, pageURL, data.NoIndex)
	}
	if note.RelativePath != "" {
		data.Breadcrumbs = nil
		parts := strings.Split(strings.TrimSuffix(filepath.ToSlash(note.RelativePath), ".md"), "/")
		folder := root
		for _, part := range parts[:max(0, len(parts)-1)] {
			var child *navFolder
			if folder != nil {
				child = folder.children[part]
				if child == nil {
					for name, candidate := range folder.children {
						if strings.EqualFold(name, part) {
							child = candidate
							break
						}
					}
				}
			}
			item := crumb{Name: part, Current: len(data.Breadcrumbs) == len(parts)-2}
			if child != nil {
				item.Notes = append([]navNote(nil), child.Notes...)
			}
			data.Breadcrumbs = append(data.Breadcrumbs, item)
			folder = child
		}
	}
	return data
}

func displayMetadataDate(date, timestamp string) (string, string) {
	if timestamp != "" {
		if value, err := time.Parse(time.RFC3339Nano, timestamp); err == nil {
			_, offset := value.Zone()
			zone := "UTC"
			if offset != 0 {
				sign := "+"
				if offset < 0 {
					sign = "-"
					offset = -offset
				}
				zone = fmt.Sprintf("UTC%s%02d:%02d", sign, offset/3600, (offset%3600)/60)
			}
			return timestamp, fmt.Sprintf("%s at %s %s", value.Format("Jan 2, 2006"), value.Format("3:04 PM"), zone)
		}
	}
	if value, err := time.Parse("2006-01-02", date); err == nil {
		return date, value.Format("Jan 2, 2006")
	}
	return date, date
}

func newFolder(name string, key ...string) *navFolder {
	folderKey := ""
	if len(key) > 0 {
		folderKey = key[0]
	}
	return &navFolder{Name: name, Key: folderKey, children: map[string]*navFolder{}}
}
func insertNote(root *navFolder, rel string, note navNote) {
	path := strings.TrimSuffix(filepath.ToSlash(rel), filepath.Ext(rel))
	parts := strings.Split(path, "/")
	folder := root
	keyParts := []string{}
	for _, part := range parts[:max(0, len(parts)-1)] {
		keyParts = append(keyParts, part)
		if folder.children[part] == nil {
			folder.children[part] = newFolder(part, strings.Join(keyParts, "/"))
		}
		folder = folder.children[part]
	}
	folder.Notes = append(folder.Notes, note)
}
func sortFolder(folder *navFolder) error {
	for _, child := range folder.children {
		if err := sortFolder(child); err != nil {
			return err
		}
		folder.Folders = append(folder.Folders, child)
	}
	sort.Slice(folder.Folders, func(i, j int) bool {
		return strings.ToLower(folder.Folders[i].Name) < strings.ToLower(folder.Folders[j].Name)
	})
	sort.Slice(folder.Notes, func(i, j int) bool {
		return strings.ToLower(folder.Notes[i].Title) < strings.ToLower(folder.Notes[j].Title)
	})
	folder.Count = len(folder.Notes)
	for _, child := range folder.Folders {
		folder.Count += child.Count
	}
	return nil
}
func setActive(folder *navFolder, url string) bool {
	active := false
	for i := range folder.Notes {
		folder.Notes[i].Active = folder.Notes[i].URL == url
		active = active || folder.Notes[i].Active
	}
	for _, child := range folder.Folders {
		childActive := setActive(child, url)
		active = active || childActive
		if childActive {
			child.Open = true
		}
	}
	for _, group := range folder.Groups {
		active = setActive(group, url) || active
	}
	return active
}

func routePath(route string) (string, error) {
	if strings.ContainsAny(route, "\\?#") {
		return "", fmt.Errorf("route contains a backslash, query, or fragment")
	}
	route = strings.Trim(route, "/")
	if route == "" {
		return "index.html", nil
	}
	segments := strings.Split(route, "/")
	for i, segment := range segments {
		decoded, err := url.PathUnescape(segment)
		if err != nil {
			return "", fmt.Errorf("invalid URL-escaped path segment")
		}
		lower := strings.ToLower(decoded)
		if !safeRouteSegment(decoded) || strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(lower, "%2e") {
			return "", fmt.Errorf("invalid path segment")
		}
		segments[i] = decoded
	}
	return filepath.Join(append(segments, "index.html")...), nil
}
func safeRouteSegment(value string) bool {
	if value == "" || value == "." || value == ".." || strings.ContainsAny(value, "/\\\x00<>:\"|?*") {
		return false
	}
	device := strings.ToLower(strings.SplitN(strings.TrimRight(value, ". "), ".", 2)[0])
	if device == "con" || device == "prn" || device == "aux" || device == "nul" {
		return false
	}
	for i := 1; i <= 9; i++ {
		if device == fmt.Sprintf("com%d", i) || device == fmt.Sprintf("lpt%d", i) {
			return false
		}
	}
	return true
}
func fingerprint(name string, data []byte) string {
	sum := sha256.Sum256(data)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	return base + "." + hex.EncodeToString(sum[:8]) + ext
}
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
func publicURL(base, route string) string {
	route = strings.TrimLeft(strings.ReplaceAll(route, "\\", "/"), "/")
	if route == "" {
		return base
	}
	return joinURL(base, route)
}
func joinURL(base, route string) string {
	if base == "" {
		base = "/"
	}
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	return base + strings.TrimLeft(route, "/")
}
func displayTitle(note *content.Note) string {
	if note.Title != "" {
		return note.Title
	}
	if note.RelativePath != "" {
		base := filepath.Base(note.RelativePath)
		return strings.TrimSuffix(base, filepath.Ext(base))
	}
	return "Untitled"
}
func defaultString(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
