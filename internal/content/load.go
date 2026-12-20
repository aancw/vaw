package content

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"gopkg.in/yaml.v3"
	"time"
)

const (
	defaultMaxFileBytes         = 8 << 20
	defaultMaxTotalBytes        = 512 << 20
	defaultMaxExpandedBytes     = 8 << 20
	defaultMaxTransclusionDepth = 8
	maxNotes                    = 100000
	maxFiles                    = 200000
	maxAssetBytes               = 32 << 20
	maxTotalAssetBytes          = 512 << 20
	maxWorkers                  = 32
)

func newMarkdown(custom renderer.NodeRenderer) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.NewFootnote(extension.WithFootnoteIDPrefixFunction(func(ast.Node) []byte {
			if site, ok := custom.(*siteRenderer); ok && site.ctx != nil && len(site.ctx.prefixes) > 0 {
				return []byte(site.ctx.prefixes[len(site.ctx.prefixes)-1])
			}
			return nil
		}))),
		goldmark.WithParserOptions(
			parser.WithInlineParsers(
				util.Prioritized(wikiParser{}, 150),
				util.Prioritized(highlightParser{}, 180),
				util.Prioritized(inlineTagParser{}, 200),
				util.Prioritized(inlineMathParser{}, 220),
			),
			parser.WithBlockParsers(util.Prioritized(mathBlockParser{}, 900)),
		),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(custom, 100))),
	)
}

type sourceFile struct {
	rel  string
	info fs.FileInfo
}

type parsedNote struct {
	note         *Note
	root         *ast.Document
	source       []byte
	lineOffset   int
	assets       map[string]Asset
	ids          map[string]string
	headingNodes map[string]ast.Node
	blockNodes   map[string]ast.Node
	blockAnchors map[string]*BlockAnchor
	diagnostics  []Diagnostic
}

type sourceResult struct {
	parsed     *parsedNote
	excluded   bool
	inputBytes int64
	err        error
}

// Load discovers public notes, resolves their public relationships, and renders
// the resulting Markdown. Private content is never copied into Site or output
// diagnostics.
func Load(opts Options) (*Site, error) {
	if opts.Vault == "" {
		return nil, errors.New("vault directory is required")
	}
	root, err := filepath.Abs(opts.Vault)
	if err != nil {
		return nil, fmt.Errorf("resolve vault path: %w", err)
	}
	rootInfo, err := os.Lstat(root)
	if err != nil {
		return nil, fmt.Errorf("read vault directory: %w", err)
	}
	if rootInfo.Mode()&fs.ModeSymlink != 0 {
		return nil, errors.New("vault directory must not be a symlink")
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("resolve vault directory: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("read vault directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("vault path is not a directory")
	}
	if opts.FollowSymlinks {
		return nil, errors.New("following symlinks is not supported because vault paths must remain inside the vault root")
	}
	if opts.ExternalDownloads {
		return nil, errors.New("external asset downloads are not supported")
	}
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open vault root: %w", err)
	}
	defer rootFS.Close()
	rootHandleInfo, err := rootFS.Stat(".")
	if err != nil || !os.SameFile(info, rootHandleInfo) {
		return nil, errors.New("vault directory changed while the build was starting")
	}

	mode := opts.Mode
	if mode == "" {
		mode = "explicit"
	}
	if mode != "explicit" && mode != "implicit" {
		return nil, fmt.Errorf("publishing mode must be explicit or implicit")
	}
	frontmatterKey := opts.FrontmatterKey
	if frontmatterKey == "" {
		frontmatterKey = "publish"
	}
	maxBytes := opts.MaxFileBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxFileBytes
	}
	maxTotalBytes := opts.MaxTotalBytes
	if maxTotalBytes <= 0 {
		maxTotalBytes = defaultMaxTotalBytes
	}
	basePath := normalizeBasePath(opts.BasePath)

	include, err := compileGlobs(opts.Include)
	if err != nil {
		return nil, fmt.Errorf("invalid content include pattern: %w", err)
	}
	exclude, err := compileGlobs(opts.Exclude)
	if err != nil {
		return nil, fmt.Errorf("invalid content exclude pattern: %w", err)
	}
	assetPolicy := opts.AssetPolicy
	if assetPolicy == "" {
		assetPolicy = "referenced"
	}
	if assetPolicy != "referenced" && assetPolicy != "allowlist" && assetPolicy != "all" {
		return nil, errors.New("asset policy must be referenced, allowlist, or all")
	}
	assetAllowlist, err := compileGlobs(opts.AssetAllowlist)
	if err != nil {
		return nil, fmt.Errorf("invalid asset allowlist pattern: %w", err)
	}
	if assetPolicy == "allowlist" && len(assetAllowlist) == 0 {
		return nil, errors.New("asset allowlist policy requires at least one allowlist pattern")
	}
	assetSearchPaths, err := normalizeAssetSearchPaths(opts.AssetSearchPaths)
	if err != nil {
		return nil, err
	}
	staticAssetSearchPaths, err := normalizeAssetSearchPaths(opts.StaticAssetSearchPaths)
	if err != nil {
		return nil, err
	}

	files := make([]sourceFile, 0, 256)
	var discovered int
	err = filepath.WalkDir(root, func(full string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if full == root {
			return nil
		}
		rel, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if hiddenPath(rel) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		fileInfo, err := entry.Info()
		if err != nil || !fileInfo.Mode().IsRegular() {
			return nil
		}
		files = append(files, sourceFile{rel: rel, info: fileInfo})
		if len(files) > maxFiles {
			return fmt.Errorf("vault contains more than %d regular files", maxFiles)
		}
		if strings.EqualFold(path.Ext(rel), ".md") {
			discovered++
			if discovered > maxNotes {
				return fmt.Errorf("vault contains more than %d Markdown files", maxNotes)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("discover vault: %w", err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })

	site := &Site{Discovered: discovered}
	assetFiles := make(map[string]sourceFile, len(files))
	for _, f := range files {
		if !safeAssetExtension(path.Ext(f.rel)) || hiddenPath(f.rel) || matchesAny(exclude, f.rel) {
			continue
		}
		if assetPolicy == "allowlist" && !matchesAny(assetAllowlist, f.rel) {
			continue
		}
		assetFiles[f.rel] = f
	}
	assets := assetIndex{root: root, files: assetFiles, dynamicPaths: assetSearchPaths, staticPaths: staticAssetSearchPaths, exclude: exclude}
	workers := opts.Concurrency
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	if workers < 1 {
		workers = 1
	}
	if workers > maxWorkers {
		workers = maxWorkers
	}
	results := make([]sourceResult, len(files))
	var totalInput int64
	var totalMu sync.Mutex
	jobs := make(chan int)
	var workersDone sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		workersDone.Add(1)
		go func() {
			defer workersDone.Done()
			for index := range jobs {
				f := files[index]
				if !strings.EqualFold(path.Ext(f.rel), ".md") {
					continue
				}
				if matchesAny(exclude, f.rel) || (len(include) > 0 && !matchesAny(include, f.rel)) {
					results[index].excluded = true
					continue
				}
				if f.info.Size() > maxBytes {
					results[index].err = fmt.Errorf("%s exceeds the %d byte Markdown limit", f.rel, maxBytes)
					continue
				}
				totalMu.Lock()
				if totalInput+f.info.Size() > maxTotalBytes {
					totalMu.Unlock()
					results[index].err = fmt.Errorf("vault Markdown input exceeds the %d byte aggregate limit", maxTotalBytes)
					continue
				}
				totalInput += f.info.Size()
				totalMu.Unlock()
				result := processSourceFile(rootFS, f, frontmatterKey, mode, maxBytes)
				totalMu.Lock()
				delta := result.inputBytes - f.info.Size()
				if result.inputBytes > 0 && delta > 0 && totalInput+delta > maxTotalBytes {
					result.err = fmt.Errorf("vault Markdown input exceeds the %d byte aggregate limit", maxTotalBytes)
				} else if result.inputBytes > 0 {
					totalInput += delta
				}
				totalMu.Unlock()
				results[index] = result
			}
		}()
	}
	for i := range files {
		jobs <- i
	}
	close(jobs)
	workersDone.Wait()
	var notes []*parsedNote
	for _, result := range results {
		if result.err != nil {
			return nil, result.err
		}
		if result.excluded {
			site.Excluded++
		}
		if result.parsed != nil {
			site.Diagnostics = append(site.Diagnostics, result.parsed.diagnostics...)
			notes = append(notes, result.parsed)
		}
	}

	if err := registerNotes(notes); err != nil {
		return nil, err
	}
	registry := makeNoteRegistry(notes)
	for _, current := range notes {
		current.ids, current.note.Headings = indexHeadings(current.root, current.source, current, registry)
		for alias := range aliasKeys(current.note.Aliases) {
			if len(registry.byKey[alias]) > 1 {
				addDiagnostic(site, current, nil, "ambiguous-alias", "an alias matches multiple published notes")
			}
		}
	}
	depth := opts.MaxTransclusionDepth
	if depth <= 0 {
		depth = defaultMaxTransclusionDepth
	}
	expandedBytes := opts.MaxExpandedBytes
	if expandedBytes <= 0 {
		expandedBytes = defaultMaxExpandedBytes
	}
	for _, current := range notes {
		if err := resolveDocument(basePath, current, registry, assets, site, !opts.DisableTransclusion); err != nil {
			return nil, fmt.Errorf("resolve %s: %w", current.note.RelativePath, err)
		}
		refreshHeadingText(current.note, current.root, current.source)
	}
	for _, current := range notes {
		replacements := transformBlockTransclusions(current.root)
		for key, node := range current.blockNodes {
			if replacement := replacements[node]; replacement != nil {
				current.blockNodes[key] = replacement
			}
		}
	}
	for _, current := range notes {
		_ = ast.Walk(current.root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering {
				if link, ok := node.(*WikiLink); ok && link.Embed && link.TransclusionTarget != nil {
					refreshTransclusionLink(link)
				} else if block, ok := node.(*TransclusionBlock); ok && block.Link != nil {
					refreshTransclusionLink(block.Link)
				}
			}
			return ast.WalkContinue, nil
		})
	}
	for _, current := range notes {
		current.note.Text = extractExpandedPlainText(current, current.source, depth, expandedBytes, site)
		current.note.Words = len(strings.Fields(current.note.Text))
	}
	seenAssets := make(map[string]bool)
	notesByURL := make(map[string]*Note, len(notes))
	notesByPath := make(map[string]*Note, len(notes))
	for _, current := range notes {
		notesByURL[withBasePath(basePath, current.note.URL)] = current.note
		notesByPath[current.note.RelativePath] = current.note
	}
	for _, current := range notes {
		ctx := &renderContext{root: current, site: site, maxDepth: depth, maxBytes: expandedBytes, notesByURL: notesByURL, notesByPath: notesByPath, basePath: basePath}
		ctx.stack = []string{current.note.RelativePath}
		customRenderer := newSiteRenderer(current, basePath, ctx)
		engine := newMarkdown(customRenderer)
		customRenderer.renderer = engine.Renderer()
		var rendered bytes.Buffer
		if err := engine.Renderer().Render(&rendered, current.source, current.root); err != nil {
			return nil, fmt.Errorf("render Markdown: %w", err)
		}
		current.note.HTML = rendered.String()
		site.Notes = append(site.Notes, current.note)
		for _, a := range current.assets {
			if !seenAssets[a.OutputPath] {
				seenAssets[a.OutputPath] = true
				site.Assets = append(site.Assets, a)
			}
		}
	}
	if assetPolicy != "referenced" {
		seen := make(map[string]bool, len(site.Assets))
		for _, asset := range site.Assets {
			seen[asset.OutputPath] = true
		}
		for _, f := range files {
			if _, ok := assetFiles[f.rel]; !ok {
				continue
			}
			if f.info.Size() > maxAssetBytes {
				return nil, fmt.Errorf("%s exceeds the %d byte attachment limit", f.rel, maxAssetBytes)
			}
			asset := Asset{SourcePath: filepath.Join(root, filepath.FromSlash(f.rel)), SourceRelativePath: f.rel, OutputPath: path.Join("assets", "media", f.rel), identity: f.info}
			asset.size = f.info.Size()
			if !seen[asset.OutputPath] {
				site.Assets = append(site.Assets, asset)
				seen[asset.OutputPath] = true
			}
		}
	}
	var totalAssetBytes int64
	for _, asset := range site.Assets {
		totalAssetBytes += asset.size
		if totalAssetBytes > maxTotalAssetBytes {
			return nil, fmt.Errorf("published attachment output exceeds the %d byte aggregate limit", maxTotalAssetBytes)
		}
	}
	if err := validateAssetPaths(site.Assets); err != nil {
		return nil, err
	}
	sort.Slice(site.Notes, func(i, j int) bool { return site.Notes[i].RelativePath < site.Notes[j].RelativePath })
	sort.Slice(site.Assets, func(i, j int) bool { return site.Assets[i].OutputPath < site.Assets[j].OutputPath })
	sort.Slice(site.Diagnostics, func(i, j int) bool {
		if site.Diagnostics[i].Path == site.Diagnostics[j].Path {
			return site.Diagnostics[i].Code < site.Diagnostics[j].Code
		}
		return site.Diagnostics[i].Path < site.Diagnostics[j].Path
	})
	return site, nil
}

func refreshTransclusionLink(link *WikiLink) {
	_, fragment, hasFragment := strings.Cut(link.Target, "#")
	if hasFragment && fragment != "" {
		link.TransclusionNodes = selectTransclusionNodes(link.TransclusionTarget, fragment)
	}
}

func processSourceFile(root *os.Root, f sourceFile, frontmatterKey, mode string, maxBytes int64) sourceResult {
	file, err := root.Open(filepath.FromSlash(f.rel))
	if err != nil {
		return sourceResult{err: fmt.Errorf("read %s: %w", f.rel, err)}
	}
	openedInfo, err := file.Stat()
	if err != nil {
		file.Close()
		return sourceResult{err: fmt.Errorf("stat %s: %w", f.rel, err)}
	}
	if !os.SameFile(f.info, openedInfo) || !openedInfo.Mode().IsRegular() {
		file.Close()
		return sourceResult{err: fmt.Errorf("%s changed while the vault was being read", f.rel)}
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	closeErr := file.Close()
	if err != nil {
		return sourceResult{err: fmt.Errorf("read %s: %w", f.rel, err)}
	}
	if closeErr != nil {
		return sourceResult{err: fmt.Errorf("close %s: %w", f.rel, closeErr)}
	}
	inputBytes := int64(len(data))
	if int64(len(data)) > maxBytes {
		return sourceResult{inputBytes: inputBytes, err: fmt.Errorf("%s exceeds the %d byte Markdown limit", f.rel, maxBytes)}
	}
	metadata, body, err := parseFrontmatter(data, frontmatterKey)
	if err != nil {
		return sourceResult{err: fmt.Errorf("%s: %w", f.rel, err)}
	}
	published, err := shouldPublish(metadata, mode, frontmatterKey)
	if err != nil {
		return sourceResult{err: fmt.Errorf("%s: %w", f.rel, err)}
	}
	if !published {
		return sourceResult{excluded: true, inputBytes: inputBytes}
	}
	note := &Note{RelativePath: f.rel}
	note.Title, err = stringMetadata(metadata, "title", strings.TrimSuffix(path.Base(f.rel), path.Ext(f.rel)))
	if err != nil {
		return sourceResult{err: fmt.Errorf("%s: %w", f.rel, err)}
	}
	note.Description, err = stringMetadata(metadata, "description", "")
	if err != nil {
		return sourceResult{err: fmt.Errorf("%s: %w", f.rel, err)}
	}
	note.Aliases, err = stringListMetadata(metadata, "aliases")
	if err != nil {
		return sourceResult{err: fmt.Errorf("%s: %w", f.rel, err)}
	}
	note.Tags, err = tagListMetadata(metadata)
	if err != nil {
		return sourceResult{err: fmt.Errorf("%s: %w", f.rel, err)}
	}
	note.Created, note.CreatedAt, err = createdMetadata(metadata)
	if err != nil {
		return sourceResult{err: fmt.Errorf("%s: %w", f.rel, err)}
	}
	note.Updated, note.UpdatedAt, err = dateMetadata(metadata, "updated")
	if err != nil {
		return sourceResult{err: fmt.Errorf("%s: %w", f.rel, err)}
	}
	note.NoIndex, err = boolMetadata(metadata, "noindex")
	if err != nil {
		return sourceResult{err: fmt.Errorf("%s: %w", f.rel, err)}
	}
	note.Slug = slugForNote(f.rel)
	if value, exists := metadata["slug"]; exists {
		slug, ok := value.(string)
		if !ok || strings.TrimSpace(slug) == "" {
			return sourceResult{err: fmt.Errorf("%s: frontmatter %q must be a non-empty string", f.rel, "slug")}
		}
		note.Slug, err = validateCustomSlug(slug)
		if err != nil {
			return sourceResult{err: fmt.Errorf("%s: frontmatter %q: %w", f.rel, "slug", err)}
		}
	}
	note.URL = routeURL(note.Slug)
	if note.Slug == "" {
		note.URL = "/"
	}
	body = stripObsidianComments(body)
	body, markers := removeBlockMarkers(body)
	doc, ok := newMarkdown(newSiteRenderer(nil, "/", nil)).Parser().Parse(text.NewReader(body)).(*ast.Document)
	if !ok {
		return sourceResult{err: fmt.Errorf("%s: Markdown parser returned an invalid document", f.rel)}
	}
	transformCallouts(doc, body)
	parsed := &parsedNote{
		note: note, source: body, root: doc, assets: map[string]Asset{},
		lineOffset: frontmatterLineOffset(data),
		ids:        map[string]string{}, blockNodes: map[string]ast.Node{}, blockAnchors: map[string]*BlockAnchor{},
		headingNodes: map[string]ast.Node{},
	}
	assignBlockAnchors(parsed, markers)
	for _, diag := range parsed.diagnostics {
		_ = diag
	}
	seenTags := make(map[string]bool)
	for _, tag := range note.Tags {
		seenTags[strings.ToLower(tag)] = true
	}
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if tag, ok := node.(*InlineTag); ok && !seenTags[strings.ToLower(tag.Value)] {
				seenTags[strings.ToLower(tag.Value)] = true
				note.Tags = append(note.Tags, tag.Value)
			}
		}
		return ast.WalkContinue, nil
	})
	return sourceResult{parsed: parsed, inputBytes: inputBytes}
}

func frontmatterLineOffset(data []byte) int {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(data, []byte("---\n")) {
		return 0
	}
	end := bytes.Index(data[4:], []byte("\n---"))
	if end < 0 {
		return 0
	}
	bodyStart := 4 + end + len("\n---")
	if bodyStart < len(data) && data[bodyStart] == '\n' {
		bodyStart++
	}
	return bytes.Count(data[:bodyStart], []byte("\n"))
}

// createdMetadata accepts Obsidian's daily-note "date" property as a fallback
// when a note does not declare "created".
func createdMetadata(meta map[string]any) (string, string, error) {
	created, timestamp, err := dateMetadata(meta, "created")
	if err != nil || created != "" {
		return created, timestamp, err
	}
	return dateMetadata(meta, "date")
}

func dateMetadata(meta map[string]any, key string) (string, string, error) {
	value, ok := meta[key]
	if !ok || value == nil {
		return "", "", nil
	}
	var date time.Time
	var timestamp string
	switch v := value.(type) {
	case time.Time:
		date = v
		if v.Hour() != 0 || v.Minute() != 0 || v.Second() != 0 || v.Nanosecond() != 0 {
			timestamp = v.Format(time.RFC3339Nano)
		}
	case string:
		v = strings.TrimSpace(v)
		if parsed, err := time.Parse("2006-01-02", v); err == nil {
			date = parsed
		} else if parsed, err := time.Parse(time.RFC3339, v); err == nil {
			date = parsed
			timestamp = parsed.Format(time.RFC3339Nano)
		} else {
			return "", "", fmt.Errorf("frontmatter %q must be an ISO date or RFC3339 timestamp", key)
		}
	default:
		return "", "", fmt.Errorf("frontmatter %q must be an ISO date or RFC3339 timestamp", key)
	}
	return date.Format("2006-01-02"), timestamp, nil
}

func boolMetadata(meta map[string]any, key string) (bool, error) {
	value, ok := meta[key]
	if !ok || value == nil {
		return false, nil
	}
	valueBool, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("frontmatter %q must be a boolean", key)
	}
	return valueBool, nil
}

func validateCustomSlug(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "/") || strings.HasSuffix(value, "/") || strings.Contains(value, "\\") {
		return "", fmt.Errorf("must contain safe path segments")
	}
	parts := strings.Split(value, "/")
	for i, part := range parts {
		if part == "" || part == "." || part == ".." || strings.HasPrefix(part, ".") {
			return "", fmt.Errorf("must contain safe path segments")
		}
		for _, r := range part {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_') {
				return "", fmt.Errorf("segments may contain only letters, digits, hyphens, and underscores")
			}
		}
		parts[i] = strings.ToLower(part)
	}
	return strings.Join(parts, "/"), nil
}

func aliasKeys(aliases []string) map[string]struct{} {
	keys := make(map[string]struct{}, len(aliases))
	for _, alias := range aliases {
		if key := normalizeKey(alias); key != "" {
			keys[key] = struct{}{}
		}
	}
	return keys
}

type blockMarker struct {
	id         string
	blockStart int
}

func removeBlockMarkers(source []byte) ([]byte, []blockMarker) {
	doc := goldmark.New().Parser().Parse(text.NewReader(source))
	masked := append([]byte(nil), source...)
	var markers []blockMarker
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		lines, ok := blockLines(node)
		if !ok || lines.Len() == 0 {
			return ast.WalkContinue, nil
		}
		line := lines.At(lines.Len() - 1)
		value := line.Value(source)
		match := blockIDPattern.FindSubmatchIndex(value)
		if match == nil || len(match) < 4 {
			return ast.WalkContinue, nil
		}
		id := string(value[match[2]:match[3]])
		start, end := line.Start+match[0], line.Start+match[1]
		if start < 0 || end > len(masked) || start >= end {
			return ast.WalkContinue, nil
		}
		markers = append(markers, blockMarker{id: id, blockStart: lines.At(0).Start})
		for i := start; i < end; i++ {
			if masked[i] != '\n' && masked[i] != '\r' {
				masked[i] = ' '
			}
		}
		return ast.WalkContinue, nil
	})
	return masked, markers
}

func blockLines(node ast.Node) (*text.Segments, bool) {
	switch n := node.(type) {
	case *ast.Paragraph:
		return n.Lines(), true
	case *ast.Heading:
		return n.Lines(), true
	default:
		return nil, false
	}
}

func assignBlockAnchors(parsed *parsedNote, markers []blockMarker) {
	byStart := make(map[int]ast.Node)
	_ = ast.Walk(parsed.root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		lines, ok := blockLines(node)
		if ok && lines.Len() > 0 {
			byStart[lines.At(0).Start] = node
		}
		return ast.WalkContinue, nil
	})
	seen := make(map[string]bool)
	for _, marker := range markers {
		key := normalizeKey(marker.id)
		if seen[key] {
			parsed.diagnostics = append(parsed.diagnostics, Diagnostic{Path: parsed.note.RelativePath, Code: "duplicate-block-id", Message: "a block identifier is duplicated", Severity: SeverityError})
			continue
		}
		seen[key] = true
		node := byStart[marker.blockStart]
		if node == nil || node.Parent() == nil {
			parsed.diagnostics = append(parsed.diagnostics, Diagnostic{Path: parsed.note.RelativePath, Code: "invalid-block-id", Message: "a block identifier could not be attached to a public block", Severity: SeverityError})
			continue
		}
		anchor := &BlockAnchor{ID: marker.id}
		node.Parent().InsertBefore(node.Parent(), node, anchor)
		parsed.blockNodes[key] = node
		parsed.blockAnchors[key] = anchor
	}
}

func validateAssetPaths(assets []Asset) error {
	assetCase := make(map[string]string, len(assets))
	for _, asset := range assets {
		key := strings.ToLower(asset.OutputPath)
		if prior, exists := assetCase[key]; exists && prior != asset.OutputPath {
			return fmt.Errorf("assets %s and %s collide on a case-insensitive filesystem", prior, asset.OutputPath)
		}
		assetCase[key] = asset.OutputPath
	}
	return nil
}

func hiddenPath(rel string) bool {
	for _, component := range strings.Split(filepath.ToSlash(rel), "/") {
		if strings.HasPrefix(component, ".") {
			return true
		}
	}
	return false
}

func compileGlobs(patterns []string) ([]*regexp.Regexp, error) {
	out := make([]*regexp.Regexp, 0, len(patterns))
	for _, pattern := range patterns {
		pattern = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(pattern)), "./")
		if pattern == "" {
			continue
		}
		var b strings.Builder
		b.WriteByte('^')
		for i := 0; i < len(pattern); i++ {
			switch pattern[i] {
			case '*':
				if i+1 < len(pattern) && pattern[i+1] == '*' {
					i++
					if i+1 < len(pattern) && pattern[i+1] == '/' {
						i++
						b.WriteString("(?:.*/)?")
					} else {
						b.WriteString(".*")
					}
				} else {
					b.WriteString("[^/]*")
				}
			case '?':
				b.WriteString("[^/]")
			default:
				b.WriteString(regexp.QuoteMeta(string(pattern[i])))
			}
		}
		b.WriteByte('$')
		re, err := regexp.Compile(b.String())
		if err != nil {
			return nil, err
		}
		out = append(out, re)
	}
	return out, nil
}

func matchesAny(patterns []*regexp.Regexp, rel string) bool {
	for _, re := range patterns {
		if re.MatchString(rel) {
			return true
		}
	}
	return false
}

func parseFrontmatter(data []byte, publishKey string) (map[string]any, []byte, error) {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(data, []byte("---\n")) {
		return map[string]any{}, data, nil
	}
	end := bytes.Index(data[4:], []byte("\n---"))
	if end < 0 {
		return nil, nil, fmt.Errorf("unclosed YAML frontmatter")
	}
	delimiterStart := 4 + end
	metaBytes := data[4:delimiterStart]
	var raw any
	decoder := yaml.NewDecoder(bytes.NewReader(metaBytes))
	if err := decoder.Decode(&raw); err != nil {
		return nil, nil, fmt.Errorf("invalid YAML frontmatter: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != nil && err != io.EOF {
		return nil, nil, fmt.Errorf("invalid YAML frontmatter: %w", err)
	} else if err == nil {
		return nil, nil, fmt.Errorf("frontmatter must contain one YAML document")
	}
	meta := make(map[string]any)
	switch values := raw.(type) {
	case nil:
	case map[string]any:
		meta = values
	default:
		return nil, nil, fmt.Errorf("frontmatter must be a YAML mapping")
	}
	if value, ok := meta[publishKey]; ok {
		if _, ok := value.(bool); !ok {
			return nil, nil, fmt.Errorf("frontmatter %q must be a boolean", publishKey)
		}
	}
	bodyStart := delimiterStart + len("\n---")
	if bodyStart < len(data) && data[bodyStart] == '\n' {
		bodyStart++
	}
	return meta, data[bodyStart:], nil
}

func shouldPublish(meta map[string]any, mode, publishKey string) (bool, error) {
	value, exists := meta[publishKey]
	if exists && value == false {
		return false, nil
	}
	if mode == "implicit" {
		return true, nil
	}
	return exists && value == true, nil
}

func stringMetadata(meta map[string]any, key, fallback string) (string, error) {
	value, ok := meta[key]
	if !ok || value == nil {
		return fallback, nil
	}
	s, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("frontmatter %q must be a string", key)
	}
	if strings.TrimSpace(s) == "" {
		return fallback, nil
	}
	return strings.TrimSpace(s), nil
}

func stringListMetadata(meta map[string]any, key string) ([]string, error) {
	value, ok := meta[key]
	if !ok || value == nil {
		return nil, nil
	}
	var values []any
	switch v := value.(type) {
	case string:
		values = []any{v}
	case []any:
		values = v
	default:
		return nil, fmt.Errorf("frontmatter %q must be a string or list of strings", key)
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]bool)
	for _, value := range values {
		s, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("frontmatter %q must contain only strings", key)
		}
		s = strings.TrimSpace(s)
		if s != "" && !seen[strings.ToLower(s)] {
			seen[strings.ToLower(s)] = true
			result = append(result, s)
		}
	}
	return result, nil
}

func tagListMetadata(meta map[string]any) ([]string, error) {
	tags, err := stringListMetadata(meta, "tags")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var result []string
	for _, tag := range tags {
		for _, part := range strings.Fields(strings.TrimPrefix(tag, "#")) {
			part = strings.TrimPrefix(part, "#")
			if part == "" {
				continue
			}
			if !validTag(part) {
				return nil, fmt.Errorf("frontmatter %q contains an invalid tag", "tags")
			}
			if !seen[strings.ToLower(part)] {
				seen[strings.ToLower(part)] = true
				result = append(result, part)
			}
		}
	}
	return result, nil
}

func validTag(value string) bool {
	if value == "" {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
		for _, r := range part {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-') {
				return false
			}
		}
	}
	return true
}

func slugForNote(rel string) string {
	stem := strings.TrimSuffix(rel, path.Ext(rel))
	if strings.EqualFold(path.Base(stem), "index") {
		stem = path.Dir(stem)
		if stem == "." {
			return ""
		}
	}
	parts := strings.Split(stem, "/")
	for i, part := range parts {
		parts[i] = slugSegment(part)
	}
	return strings.Trim(strings.Join(parts, "/"), "/")
}

func slugSegment(value string) string {
	var b strings.Builder
	separator := false
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if separator && b.Len() > 0 {
				b.WriteByte('-')
			}
			separator = false
			b.WriteRune(r)
		} else {
			separator = true
		}
	}
	return strings.Trim(b.String(), "-_")
}

func routeURL(slug string) string {
	if slug == "" {
		return "/"
	}
	parts := strings.Split(slug, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return "/" + strings.Join(parts, "/") + "/"
}

func normalizeBasePath(base string) string {
	base = strings.TrimSpace(base)
	if base == "" || base == "/" {
		return "/"
	}
	base = "/" + strings.Trim(base, "/") + "/"
	return base
}

func withBasePath(base, target string) string {
	if strings.HasPrefix(target, "#") {
		return target
	}
	if target == "/" {
		return base
	}
	return strings.TrimRight(base, "/") + target
}

func stripObsidianComments(markdown []byte) []byte {
	// Protect code ranges identified by Goldmark itself. Looking for fence
	// delimiters with a separate scanner can disagree with Markdown's grammar
	// (for example, a backtick in a backtick fence's info string invalidates it).
	var protected []sourceRange
	doc := goldmark.New().Parser().Parse(text.NewReader(markdown))
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			segments := n.Lines()
			if segments.Len() > 0 {
				protected = append(protected, sourceRange{start: segments.At(0).Start, end: segments.At(segments.Len() - 1).Stop})
			}
		case *ast.CodeSpan:
			for child := n.FirstChild(); child != nil; child = child.NextSibling() {
				if value, ok := child.(*ast.Text); ok {
					protected = append(protected, sourceRange{start: value.Segment.Start, end: value.Segment.Stop})
				}
			}
		}
		return ast.WalkContinue, nil
	})
	sort.Slice(protected, func(i, j int) bool { return protected[i].start < protected[j].start })
	protected = mergeRanges(protected)

	var out bytes.Buffer
	comment := false
	protectedIndex := 0
	for i := 0; i < len(markdown); {
		if comment {
			end := bytes.Index(markdown[i:], []byte("%%"))
			if end < 0 {
				break
			}
			i += end + 2
			comment = false
			continue
		}
		for protectedIndex < len(protected) && protected[protectedIndex].end <= i {
			protectedIndex++
		}
		if protectedIndex < len(protected) && protected[protectedIndex].start <= i && i < protected[protectedIndex].end {
			end := protected[protectedIndex].end
			out.Write(markdown[i:end])
			i = end
			continue
		}
		if i+1 < len(markdown) && markdown[i] == '%' && markdown[i+1] == '%' {
			comment = true
			i += 2
			continue
		}
		out.WriteByte(markdown[i])
		i++
	}
	return out.Bytes()
}

type sourceRange struct{ start, end int }

func mergeRanges(ranges []sourceRange) []sourceRange {
	if len(ranges) < 2 {
		return ranges
	}
	merged := ranges[:1]
	for _, next := range ranges[1:] {
		last := &merged[len(merged)-1]
		if next.start <= last.end {
			if next.end > last.end {
				last.end = next.end
			}
		} else {
			merged = append(merged, next)
		}
	}
	return merged
}
