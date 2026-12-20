package content

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Heading is a public heading with a deterministic fragment identifier.
type Heading struct {
	Level    int
	Text, ID string
}

// MatchesTitleHeading also recognizes filename titles such as getting-started
// when the author writes a spaced heading, without changing the source title.
func MatchesTitleHeading(title, heading string) bool {
	normalize := func(value string) string {
		value = strings.NewReplacer("-", " ", "_", " ").Replace(value)
		return strings.ToLower(strings.Join(strings.Fields(value), " "))
	}
	return normalize(title) != "" && normalize(title) == normalize(heading)
}

type Link struct {
	Target, Label, URL string
	Context, Heading   string
	// Kind is "link" for a normal note relationship and "transclusion" when
	// the source note embeds the target note's content.
	Kind string
}
type Note struct {
	RelativePath, Slug, URL, Title, Description string
	Created, Updated                            string
	CreatedAt, UpdatedAt                        string
	Aliases, Tags                               []string
	Headings                                    []Heading
	Links, Backlinks                            []Link
	HTML, Text                                  string
	Words                                       int
	NoIndex                                     bool
}
type Asset struct {
	SourcePath, SourceRelativePath, OutputPath string
	identity                                   fs.FileInfo
	size                                       int64
}

// Open returns an attachment only if it is still the regular file discovered
// during Load. The root handle contains path traversal and symlink escapes.
func (asset Asset) Open(root *os.Root) (*os.File, error) {
	if root == nil || asset.identity == nil || asset.SourceRelativePath == "" {
		return nil, fmt.Errorf("attachment source has no verified identity")
	}
	relative := filepath.ToSlash(asset.SourceRelativePath)
	clean := path.Clean(relative)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(relative) {
		return nil, fmt.Errorf("attachment source path is unsafe")
	}
	file, err := root.Open(filepath.FromSlash(clean))
	if err != nil {
		return nil, fmt.Errorf("open attachment source: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("stat attachment source: %w", err)
	}
	if !info.Mode().IsRegular() || !os.SameFile(asset.identity, info) || info.Size() != asset.identity.Size() || !info.ModTime().Equal(asset.identity.ModTime()) {
		file.Close()
		return nil, fmt.Errorf("attachment source changed after discovery")
	}
	return file, nil
}

const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

type Diagnostic struct {
	Path, Code, Message string
	Severity            string
	Line                int `json:",omitempty"`
}

func (d Diagnostic) SeverityLevel() string {
	if d.Severity == SeverityWarning {
		return SeverityWarning
	}
	return SeverityError
}

func (d Diagnostic) IsError() bool { return d.SeverityLevel() == SeverityError }

type Site struct {
	Notes                []*Note
	Assets               []Asset
	Diagnostics          []Diagnostic
	Discovered, Excluded int
}

type Options struct {
	Vault, BasePath, Mode, FrontmatterKey string
	Include, Exclude                      []string
	MaxFileBytes                          int64
	MaxTotalBytes                         int64
	MaxTransclusionDepth                  int
	MaxExpandedBytes                      int64
	DisableTransclusion                   bool
	Concurrency                           int
	AssetPolicy                           string
	AssetAllowlist                        []string
	AssetSearchPaths                      []string
	StaticAssetSearchPaths                []string
	FollowSymlinks                        bool
	ExternalDownloads                     bool
}

// Load performs discovery, publication filtering, parsing and public-only resolution.
// Implemented in load.go.
