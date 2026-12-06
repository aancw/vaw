package builder

import (
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
)

type sitemapEntry struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}
type sitemap struct {
	XMLName xml.Name       `xml:"urlset"`
	XMLNS   string         `xml:"xmlns,attr"`
	URLs    []sitemapEntry `xml:"url"`
}
type sitemapIndex struct {
	XMLName xml.Name       `xml:"sitemapindex"`
	XMLNS   string         `xml:"xmlns,attr"`
	Maps    []sitemapEntry `xml:"sitemap"`
}
type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	Guid        string `xml:"guid"`
	PubDate     string `xml:"pubDate,omitempty"`
}
type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Items       []rssItem `xml:"item"`
}
type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

func writeMetadata(dir string, c config.Config, s *content.Site) error {
	noindex := c.Preview && !c.Deployment.PreviewIndexing
	robots := "User-agent: *\nAllow: /\n"
	if noindex {
		robots = "User-agent: *\nDisallow: /\n"
	}
	if c.Site.BaseURL != "" && !noindex {
		base := strings.TrimRight(c.Site.BaseURL, "/")
		if c.Features.Sitemap {
			sm := sitemap{XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
			for _, n := range s.Notes {
				if n.NoIndex {
					continue
				}
				sm.URLs = append(sm.URLs, sitemapEntry{Loc: base + n.URL, LastMod: n.Updated})
			}
			if len(sm.URLs) <= 50000 {
				if e := writeXML(filepath.Join(dir, "sitemap.xml"), sm); e != nil {
					return e
				}
			} else {
				index := sitemapIndex{XMLNS: sm.XMLNS}
				for start := 0; start < len(sm.URLs); start += 50000 {
					end := start + 50000
					if end > len(sm.URLs) {
						end = len(sm.URLs)
					}
					name := fmt.Sprintf("sitemap-%d.xml", start/50000+1)
					if e := writeXML(filepath.Join(dir, name), sitemap{XMLNS: sm.XMLNS, URLs: sm.URLs[start:end]}); e != nil {
						return e
					}
					index.Maps = append(index.Maps, sitemapEntry{Loc: base + "/" + name})
				}
				if e := writeXML(filepath.Join(dir, "sitemap.xml"), index); e != nil {
					return e
				}
			}
			robots += "Sitemap: " + base + "/sitemap.xml\n"
		}
		if c.Features.RSS {
			feed := rssFeed{Version: "2.0", Channel: rssChannel{Title: c.Site.Title, Link: base + "/", Description: c.Site.Description}}
			notes := append([]*content.Note(nil), s.Notes...)
			sort.Slice(notes, func(i, j int) bool {
				a := notes[i].Created
				if a == "" {
					a = notes[i].Updated
				}
				b := notes[j].Created
				if b == "" {
					b = notes[j].Updated
				}
				if a == b {
					return notes[i].URL < notes[j].URL
				}
				return a > b
			})
			for _, n := range notes {
				if n.NoIndex {
					continue
				}
				if len(feed.Channel.Items) >= 100 {
					break
				}
				desc := []rune(n.Text)
				if len(desc) > 400 {
					desc = desc[:400]
				}
				date := n.Created
				if date == "" {
					date = n.Updated
				}
				pubDate := ""
				for _, layout := range []string{time.RFC3339, "2006-01-02"} {
					if parsed, e := time.Parse(layout, date); e == nil {
						pubDate = parsed.Format(time.RFC1123Z)
						break
					}
				}
				feed.Channel.Items = append(feed.Channel.Items, rssItem{Title: n.Title, Link: base + n.URL, Guid: base + n.URL, Description: html.EscapeString(string(desc)), PubDate: pubDate})
			}
			if e := writeXML(filepath.Join(dir, "rss.xml"), feed); e != nil {
				return e
			}
		}
	}
	return os.WriteFile(filepath.Join(dir, "robots.txt"), []byte(robots), 0644)
}
func writeXML(p string, value any) error {
	data, e := xml.MarshalIndent(value, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(p, append([]byte(xml.Header), data...), 0644)
}

func prepareBranding(dir string, c config.Config) (config.Config, error) {
	if c.Site.Favicon == "" || strings.HasPrefix(c.Site.Favicon, "https://") || strings.HasPrefix(c.Site.Favicon, "http://") {
		return c, nil
	}
	ext := strings.ToLower(filepath.Ext(c.Site.Favicon))
	if ext != ".ico" && ext != ".png" && ext != ".jpg" && ext != ".webp" {
		return c, fmt.Errorf("local favicon must be ICO, PNG, JPG or WebP")
	}
	info, e := os.Lstat(c.Site.Favicon)
	if e != nil {
		return c, e
	}
	if !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return c, fmt.Errorf("favicon must be a regular file no larger than 2 MiB")
	}
	data, e := os.ReadFile(c.Site.Favicon)
	if e != nil {
		return c, e
	}
	sum := sha256.Sum256(data)
	name := fmt.Sprintf("favicon-%x%s", sum[:8], ext)
	if e = os.MkdirAll(filepath.Join(dir, "assets"), 0755); e != nil {
		return c, e
	}
	if e = os.WriteFile(filepath.Join(dir, "assets", name), data, 0644); e != nil {
		return c, e
	}
	c.Site.Favicon = c.BasePath() + "assets/" + name
	return c, nil
}
