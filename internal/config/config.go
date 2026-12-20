package config

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Site struct {
		Title       string `yaml:"title"`
		Description string `yaml:"description"`
		BaseURL     string `yaml:"base_url"`
		Language    string `yaml:"language"`
		Author      string `yaml:"author"`
		Favicon     string `yaml:"favicon"`
	} `yaml:"site"`
	Content struct {
		Directory string   `yaml:"directory"`
		Include   []string `yaml:"include"`
		Exclude   []string `yaml:"exclude"`
	} `yaml:"content"`
	Output struct {
		Directory string `yaml:"directory"`
	} `yaml:"output"`
	Publishing struct {
		Mode           string `yaml:"mode"`
		FrontmatterKey string `yaml:"frontmatter_key"`
		Strict         bool   `yaml:"strict"`
	} `yaml:"publishing"`
	Theme struct {
		Name         string `yaml:"name"`
		Appearance   string `yaml:"appearance"`
		Typography   string `yaml:"typography"`
		CustomCSS    string `yaml:"custom_css"`
		Directory    string `yaml:"directory"`
		AccentColor  string `yaml:"accent_color"`
		ContentWidth string `yaml:"content_width"`
	} `yaml:"theme"`
	Markdown struct {
		Transclusion         bool `yaml:"transclusion"`
		Mermaid              bool `yaml:"mermaid"`
		Math                 bool `yaml:"math"`
		MaxTransclusionDepth int  `yaml:"max_transclusion_depth"`
		MaxExpandedBytes     int  `yaml:"max_expanded_bytes"`
	} `yaml:"markdown"`
	Assets struct {
		Policy            string   `yaml:"policy"`
		Allowlist         []string `yaml:"allowlist"`
		Dynamic           bool     `yaml:"dynamic"`
		SearchPaths       []string `yaml:"search_paths"`
		Static            bool     `yaml:"static"`
		StaticPaths       []string `yaml:"static_paths"`
		FollowSymlinks    bool     `yaml:"follow_symlinks"`
		ExternalDownloads bool     `yaml:"external_downloads"`
	} `yaml:"assets"`
	Navigation struct {
		Explorer        bool              `yaml:"explorer"`
		Breadcrumbs     bool              `yaml:"breadcrumbs"`
		Tags            bool              `yaml:"tags"`
		TableOfContents bool              `yaml:"table_of_contents"`
		SortBy          string            `yaml:"sort_by"`
		Groups          []NavigationGroup `yaml:"groups"`
	} `yaml:"navigation"`
	Search struct {
		Enabled       bool `yaml:"enabled"`
		Fuzzy         bool `yaml:"fuzzy"`
		IndexHeadings bool `yaml:"index_headings"`
		IndexContent  bool `yaml:"index_content"`
	} `yaml:"search"`
	Graph struct {
		Enabled    bool `yaml:"enabled"`
		Global     bool `yaml:"global"`
		Local      bool `yaml:"local"`
		Tags       bool `yaml:"tags"`
		LocalDepth int  `yaml:"local_depth"`
		MaxNodes   int  `yaml:"max_nodes"`
	} `yaml:"graph"`
	Features struct {
		Backlinks   bool `yaml:"backlinks"`
		LinkPreview bool `yaml:"link_preview"`
		ReadingTime bool `yaml:"reading_time"`
		CopyCode    bool `yaml:"copy_code"`
		RSS         bool `yaml:"rss"`
		Sitemap     bool `yaml:"sitemap"`
	} `yaml:"features"`
	Build struct {
		Incremental    bool   `yaml:"incremental"`
		CacheDirectory string `yaml:"cache_directory"`
		Concurrency    int    `yaml:"concurrency"`
	} `yaml:"build"`
	Deployment struct {
		Provider         string `yaml:"provider"`
		ProductionBranch string `yaml:"production_branch"`
		PreviewIndexing  bool   `yaml:"preview_indexing"`
	} `yaml:"deployment"`
	Server struct {
		Host       string `yaml:"host"`
		Port       int    `yaml:"port"`
		LiveReload bool   `yaml:"live_reload"`
	} `yaml:"server"`
	// Preview is derived from documented provider variables; never set by note content.
	Preview bool `yaml:"-"`
}

// NavigationGroup orders eligible notes in the explorer and reading sequence.
// Notes are vault-relative Markdown paths; unpublished paths are ignored.
type NavigationGroup struct {
	Title string   `yaml:"title"`
	Notes []string `yaml:"notes"`
}

func Defaults() Config {
	var c Config
	c.Site.Title = "My Notes"
	c.Site.Language = "en"
	c.Content.Directory = "content"
	c.Content.Include = []string{"**/*.md"}
	c.Content.Exclude = []string{"Private/**", "Templates/**"}
	c.Output.Directory = "dist"
	c.Publishing.Mode = "explicit"
	c.Publishing.FrontmatterKey = "publish"
	c.Publishing.Strict = false
	c.Theme.Appearance = "system"
	c.Theme.Typography = "editorial"
	c.Theme.Name = "default"
	c.Theme.AccentColor = "#2856c5"
	c.Theme.ContentWidth = "780px"
	c.Markdown.Transclusion = true
	c.Markdown.Mermaid = true
	c.Markdown.Math = true
	c.Markdown.MaxTransclusionDepth = 8
	c.Markdown.MaxExpandedBytes = 8 << 20
	c.Assets.Policy = "referenced"
	c.Assets.Dynamic = true
	c.Assets.Static = false
	c.Navigation.Explorer = true
	c.Navigation.Breadcrumbs = true
	c.Navigation.Tags = true
	c.Navigation.TableOfContents = true
	c.Navigation.SortBy = "name"
	c.Search.Enabled = true
	c.Search.Fuzzy = true
	c.Search.IndexHeadings = true
	c.Search.IndexContent = true
	c.Graph.Enabled = true
	c.Graph.Global = true
	c.Graph.Local = true
	c.Graph.Tags = true
	c.Graph.LocalDepth = 1
	c.Graph.MaxNodes = 1000
	c.Features.Backlinks = true
	c.Features.LinkPreview = true
	c.Features.ReadingTime = true
	c.Features.CopyCode = true
	c.Features.RSS = true
	c.Features.Sitemap = true
	c.Build.Incremental = true
	c.Build.CacheDirectory = ".vaw/cache"
	c.Deployment.ProductionBranch = "main"
	c.Server.Host = "127.0.0.1"
	c.Server.Port = 8080
	c.Server.LiveReload = true
	return c
}

// Read resolves file-relative paths before applying supported environment overrides.
// Semantic validation follows CLI overrides, or is performed directly by Load.
func Read(filename string, required bool) (Config, error) {
	c := Defaults()
	f, err := os.Open(filename)
	if err != nil && (!os.IsNotExist(err) || required) {
		return c, err
	}
	if err == nil {
		defer f.Close()
		info, e := f.Stat()
		if e != nil {
			return c, e
		}
		if !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return c, fmt.Errorf("configuration must be a regular file no larger than 1 MiB")
		}
		d := yaml.NewDecoder(io.LimitReader(f, 1<<20))
		d.KnownFields(true)
		if err = d.Decode(&c); err != nil {
			return c, fmt.Errorf("configuration: %w", err)
		}
		var extra any
		if err = d.Decode(&extra); err != io.EOF {
			return c, fmt.Errorf("configuration must contain one YAML document")
		}
	}
	base := filepath.Dir(filename)
	for _, p := range []*string{&c.Content.Directory, &c.Output.Directory, &c.Theme.CustomCSS, &c.Theme.Directory, &c.Build.CacheDirectory} {
		if *p != "" && !filepath.IsAbs(*p) {
			*p = filepath.Join(base, *p)
		}
	}
	if c.Site.Favicon != "" && !filepath.IsAbs(c.Site.Favicon) && !strings.Contains(c.Site.Favicon, ":") {
		c.Site.Favicon = filepath.Join(base, c.Site.Favicon)
	}
	if s := os.Getenv("VAW_VAULT"); s != "" {
		c.Content.Directory = s
	}
	if s := os.Getenv("VAW_SITE_TITLE"); s != "" {
		c.Site.Title = s
	}
	if s := os.Getenv("VAW_OUTPUT"); s != "" {
		c.Output.Directory = s
	}
	if s := os.Getenv("VAW_BASE_URL"); s != "" {
		c.Site.BaseURL = s
	}
	if c.Deployment.Provider == "cloudflare-pages" && os.Getenv("CF_PAGES") == "1" {
		c.Preview = os.Getenv("CF_PAGES_BRANCH") != "" && os.Getenv("CF_PAGES_BRANCH") != c.Deployment.ProductionBranch
	}
	if c.Deployment.Provider == "cloudflare-workers" && os.Getenv("WORKERS_CI") == "1" {
		c.Preview = os.Getenv("WORKERS_CI_BRANCH") != "" && os.Getenv("WORKERS_CI_BRANCH") != c.Deployment.ProductionBranch
	}
	if s, ok := os.LookupEnv("VAW_PREVIEW"); ok {
		v, e := strconv.ParseBool(s)
		if e != nil {
			return c, fmt.Errorf("VAW_PREVIEW must be a boolean")
		}
		c.Preview = v
	}
	return c, nil
}

// Load reads and validates configuration when no later overrides are needed.
func Load(filename string, required bool) (Config, error) {
	c, err := Read(filename, required)
	if err != nil {
		return c, err
	}
	return c, c.Validate()
}
func (c Config) Validate() error {
	if strings.TrimSpace(c.Site.Title) == "" {
		return fmt.Errorf("site.title must not be empty")
	}
	if !regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`).MatchString(c.Site.Language) {
		return fmt.Errorf("site.language must be a language tag such as en or en-US")
	}
	if c.Site.Favicon != "" && !filepath.IsAbs(c.Site.Favicon) && strings.Contains(c.Site.Favicon, ":") {
		u, e := url.Parse(c.Site.Favicon)
		if e != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
			return fmt.Errorf("site.favicon must be a local file or HTTP(S) URL")
		}
	}
	if c.Content.Directory == "" || c.Output.Directory == "" {
		return fmt.Errorf("content.directory and output.directory must not be empty")
	}
	if c.Publishing.Mode != "explicit" && c.Publishing.Mode != "implicit" {
		return fmt.Errorf("publishing.mode must be explicit or implicit")
	}
	if c.Publishing.FrontmatterKey == "" {
		return fmt.Errorf("publishing.frontmatter_key must not be empty")
	}
	if c.Site.BaseURL != "" {
		u, e := url.Parse(c.Site.BaseURL)
		if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return fmt.Errorf("site.base_url must be an HTTP(S) URL without credentials, query or fragment")
		}
		for _, s := range strings.Split(u.Path, "/") {
			if s == ".." || s == "." {
				return fmt.Errorf("site.base_url contains unsafe path")
			}
		}
	}
	if c.Theme.Appearance != "system" && c.Theme.Appearance != "light" && c.Theme.Appearance != "dark" {
		return fmt.Errorf("theme.appearance must be system, light or dark")
	}
	if c.Theme.Typography != "editorial" && c.Theme.Typography != "technical" && c.Theme.Typography != "minimal" {
		return fmt.Errorf("theme.typography must be editorial, technical or minimal")
	}
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port must be 1..65535")
	}
	if c.Theme.Name != "default" {
		return fmt.Errorf("theme.name must be default; use theme.directory for overrides")
	}
	if !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(c.Theme.AccentColor) {
		return fmt.Errorf("theme.accent_color must be a six-digit hex color")
	}
	if !regexp.MustCompile(`^[1-9][0-9]{0,3}(px|ch|rem)$`).MatchString(c.Theme.ContentWidth) {
		return fmt.Errorf("theme.content_width must be a positive integer with px, ch or rem units")
	}
	if c.Markdown.MaxTransclusionDepth < 1 || c.Markdown.MaxTransclusionDepth > 32 || c.Markdown.MaxExpandedBytes < 1024 || c.Markdown.MaxExpandedBytes > 64<<20 {
		return fmt.Errorf("markdown expansion limits require depth 1..32 and bytes 1024..67108864")
	}
	if c.Graph.LocalDepth < 1 || c.Graph.LocalDepth > 5 || c.Graph.MaxNodes < 1 || c.Graph.MaxNodes > 10000 {
		return fmt.Errorf("graph.local_depth must be 1..5 and max_nodes 1..10000")
	}
	if c.Build.Concurrency < 0 || c.Build.Concurrency > 256 {
		return fmt.Errorf("build.concurrency must be 0..256")
	}
	if c.Navigation.SortBy != "name" && c.Navigation.SortBy != "title" {
		return fmt.Errorf("navigation.sort_by must be name or title")
	}
	if c.Deployment.Provider != "" && c.Deployment.Provider != "cloudflare-pages" && c.Deployment.Provider != "static" && c.Deployment.Provider != "github-pages" && c.Deployment.Provider != "cloudflare-workers" {
		return fmt.Errorf("unsupported deployment.provider")
	}
	if c.Build.CacheDirectory == "" {
		return fmt.Errorf("build.cache_directory cannot be empty")
	}
	if c.Assets.Policy != "referenced" && c.Assets.Policy != "allowlist" && c.Assets.Policy != "all" {
		return fmt.Errorf("assets.policy must be referenced, allowlist or all")
	}
	for _, field := range []struct {
		name   string
		values []string
	}{
		{"assets.search_paths", c.Assets.SearchPaths},
		{"assets.static_paths", c.Assets.StaticPaths},
	} {
		for _, value := range field.values {
			normalized := strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
			clean := path.Clean(normalized)
			if normalized == "" || path.IsAbs(normalized) || (len(normalized) >= 2 && normalized[1] == ':') || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || hasParentSegment(normalized) || hiddenConfigPath(clean) {
				return fmt.Errorf("%s entries must be visible relative directories", field.name)
			}
		}
	}
	if c.Assets.FollowSymlinks || c.Assets.ExternalDownloads {
		return fmt.Errorf("asset symlink following and external downloads are unsupported; keep both false")
	}
	return nil
}

func hiddenConfigPath(value string) bool {
	for _, segment := range strings.Split(value, "/") {
		if strings.HasPrefix(segment, ".") {
			return true
		}
	}
	return false
}

func hasParentSegment(value string) bool {
	for _, segment := range strings.Split(value, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}
func (c Config) BasePath() string {
	u, _ := url.Parse(c.Site.BaseURL)
	if u == nil {
		return "/"
	}
	return strings.TrimRight(u.EscapedPath(), "/") + "/"
}
