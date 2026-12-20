package content

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
)

type noteRegistry struct {
	byPath map[string]*parsedNote
	byKey  map[string][]*parsedNote
}

type assetIndex struct {
	root         string
	files        map[string]sourceFile
	dynamicPaths []string
	staticPaths  []string
	exclude      []*regexp.Regexp
}

func registerNotes(notes []*parsedNote) error {
	seen := make(map[string]string, len(notes))
	reserved := map[string]bool{"assets": true, "tags": true, "graph": true, "search": true, "browse": true, "404": true, "sitemap": true, "robots": true, "rss": true}
	for _, parsed := range notes {
		slug := parsed.note.Slug
		firstSegment := strings.Split(slug, "/")[0]
		if reserved[strings.ToLower(firstSegment)] {
			return fmt.Errorf("%s resolves to a reserved website route", parsed.note.RelativePath)
		}
		key := strings.ToLower(strings.Trim(slug, "/"))
		if old, exists := seen[key]; exists {
			return fmt.Errorf("notes %s and %s resolve to the same website route", old, parsed.note.RelativePath)
		}
		seen[key] = parsed.note.RelativePath
	}
	return nil
}

func makeNoteRegistry(notes []*parsedNote) noteRegistry {
	registry := noteRegistry{byPath: make(map[string]*parsedNote, len(notes)), byKey: make(map[string][]*parsedNote, len(notes)*4)}
	registerKey := func(note *parsedNote, key string) {
		key = normalizeKey(key)
		if key == "" {
			return
		}
		for _, candidate := range registry.byKey[key] {
			if candidate == note {
				return
			}
		}
		registry.byKey[key] = append(registry.byKey[key], note)
	}
	for _, note := range notes {
		fullPath := normalizeKey(strings.TrimSuffix(note.note.RelativePath, path.Ext(note.note.RelativePath)))
		registry.byPath[fullPath] = note
		keys := []string{fullPath, strings.TrimSuffix(path.Base(note.note.RelativePath), path.Ext(note.note.RelativePath)), note.note.Title, note.note.Slug}
		keys = append(keys, note.note.Aliases...)
		for _, key := range keys {
			registerKey(note, key)
		}
	}
	// CONTEXT.md is a folder context note: wikilinks may address the folder by
	// name or vault-relative path instead of the literal CONTEXT filename.
	for _, note := range notes {
		if !isFolderContextNote(note.note.RelativePath) {
			continue
		}
		folder := path.Dir(note.note.RelativePath)
		if folder == "." {
			continue
		}
		folderKey := normalizeKey(folder)
		if folderKey == "" {
			continue
		}
		if _, exists := registry.byPath[folderKey]; !exists {
			registry.byPath[folderKey] = note
		}
		registerKey(note, path.Base(folder))
	}
	return registry
}

func isFolderContextNote(relativePath string) bool {
	base := strings.TrimSuffix(path.Base(relativePath), path.Ext(relativePath))
	return strings.EqualFold(base, "CONTEXT")
}

func normalizeKey(value string) string {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, "\\", "/")
	value = strings.TrimPrefix(value, "./")
	value = strings.Trim(value, "/")
	value = strings.TrimSuffix(value, ".md")
	value = path.Clean(value)
	if value == "." || value == ".." || strings.HasPrefix(value, "../") {
		return ""
	}
	return strings.ToLower(value)
}

func resolveNoteReference(registry noteRegistry, current *parsedNote, raw string) (*parsedNote, string, bool) {
	pathPart, fragment, hasFragment := strings.Cut(strings.TrimSpace(raw), "#")
	pathPart = strings.TrimSpace(pathPart)
	if pathPart == "" {
		pathPart = strings.TrimSuffix(current.note.RelativePath, path.Ext(current.note.RelativePath))
	}
	pathPart = strings.ReplaceAll(pathPart, "\\", "/")
	if decoded, err := url.PathUnescape(pathPart); err == nil {
		pathPart = decoded
	}
	pathPart = strings.TrimPrefix(pathPart, "/")
	if ext := path.Ext(pathPart); ext != "" && !strings.EqualFold(ext, ".md") {
		return nil, "", false
	}
	pathPart = strings.TrimSuffix(pathPart, path.Ext(pathPart))
	if pathPart == "" {
		pathPart = strings.TrimSuffix(current.note.RelativePath, path.Ext(current.note.RelativePath))
	}
	var target *parsedNote
	cleanTarget := path.Clean(pathPart)
	if path.IsAbs(pathPart) || cleanTarget == ".." {
		return nil, "", false
	}
	if strings.Contains(pathPart, "/") || strings.HasPrefix(pathPart, "../") || strings.HasPrefix(pathPart, "./") {
		if !strings.HasPrefix(pathPart, "../") && !strings.HasPrefix(pathPart, "./") {
			if candidate := registry.byPath[normalizeKey(pathPart)]; candidate != nil {
				target = candidate
			}
		}
		if target == nil {
			relative := path.Clean(path.Join(path.Dir(current.note.RelativePath), pathPart))
			if relative != ".." && !strings.HasPrefix(relative, "../") {
				target = registry.byPath[normalizeKey(relative)]
			}
		}
	} else {
		// A sibling note is the least surprising resolution when filenames repeat.
		sibling := path.Clean(path.Join(path.Dir(current.note.RelativePath), pathPart))
		if candidate := registry.byPath[normalizeKey(sibling)]; candidate != nil {
			target = candidate
		} else {
			candidates := registry.byKey[normalizeKey(pathPart)]
			if len(candidates) == 1 {
				target = candidates[0]
			}
		}
	}
	if target == nil {
		return nil, "", false
	}
	fragmentID := ""
	if hasFragment && strings.TrimSpace(fragment) != "" {
		fragment = strings.TrimSpace(fragment)
		if strings.HasPrefix(fragment, "^") {
			fragmentID = strings.TrimPrefix(fragment, "^")
			if _, exists := target.blockNodes[normalizeKey(fragmentID)]; !exists {
				return target, "", false
			}
		} else {
			fragmentID = target.ids[normalizeKey(fragment)]
			if fragmentID == "" {
				return target, "", false
			}
		}
	}
	urlPath := target.note.URL
	if fragmentID != "" {
		urlPath += "#" + url.PathEscape(fragmentID)
	}
	return target, urlPath, true
}

func selectTransclusionNodes(target *parsedNote, fragment string) []ast.Node {
	if target == nil || fragment == "" {
		return nil
	}
	if strings.HasPrefix(fragment, "^") {
		key := normalizeKey(strings.TrimPrefix(fragment, "^"))
		block := target.blockNodes[key]
		if block == nil {
			return nil
		}
		selection := make([]ast.Node, 0, 2)
		if anchor := target.blockAnchors[key]; anchor != nil {
			selection = append(selection, anchor)
		}
		selection = append(selection, block)
		return selection
	}
	heading := target.headingNodes[normalizeKey(fragment)]
	if heading == nil {
		return nil
	}
	level := heading.(*ast.Heading).Level
	selection := []ast.Node{heading}
	for sibling := heading.NextSibling(); sibling != nil; sibling = sibling.NextSibling() {
		if next, ok := sibling.(*ast.Heading); ok && next.Level <= level {
			break
		}
		selection = append(selection, sibling)
	}
	return selection
}

func standaloneNoteEmbed(link *WikiLink) bool {
	paragraph, ok := link.Parent().(*ast.Paragraph)
	return ok && paragraph.FirstChild() == link && link.NextSibling() == nil
}

func resolveDocument(basePath string, current *parsedNote, registry noteRegistry, assets assetIndex, site *Site, enableTransclusion bool) error {
	type pendingRelationship struct {
		target *parsedNote
		url    string
		kind   string
		node   ast.Node
	}
	var pending []pendingRelationship
	walkErr := ast.Walk(current.root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *InlineTag:
			n.URL = withBasePath(basePath, tagURL(n.Value))
			return ast.WalkSkipChildren, nil
		case *WikiLink:
			note, targetURL, ok := resolveNoteReference(registry, current, n.Target)
			if note != nil && !ok {
				n.Display = "Unavailable note"
				site.Diagnostics = append(site.Diagnostics, diagnostic(current, n, "broken-heading", "a note heading or block reference is unavailable", SeverityError))
				return ast.WalkContinue, nil
			}
			if ok {
				n.Resolved = true
				n.ResolvedNote = note.note
				n.URL = withBasePath(basePath, targetURL)
				n.Display = n.Label
				if n.Display == "" {
					n.Display = note.note.Title
				}
				if n.Embed {
					n.TransclusionTarget = note
					_, fragment, hasFragment := strings.Cut(n.Target, "#")
					if hasFragment && fragment != "" {
						n.TransclusionNodes = selectTransclusionNodes(note, fragment)
					}
					if !standaloneNoteEmbed(n) {
						n.EmbedFallback = true
						n.TransclusionNodes = nil
						n.TransclusionTarget = nil
						addDiagnostic(site, current, n, "inline-transclusion", "note embeds with surrounding inline text are rendered as links; place the embed on its own line to expand it")
					} else if !enableTransclusion {
						n.EmbedFallback = true
						n.TransclusionNodes = nil
						n.TransclusionTarget = nil
						addDiagnostic(site, current, n, "transclusion-disabled", "note transclusion is disabled by configuration")
					}
				}
				kind := "link"
				if n.Embed && n.TransclusionTarget != nil {
					kind = "transclusion"
				}
				pending = append(pending, pendingRelationship{target: note, url: n.URL, kind: kind, node: n})
				return ast.WalkSkipChildren, nil
			}
			if n.Embed {
				if asset, assetURL, ok := resolveAsset(assets, current, n.Target); ok {
					n.Resolved = true
					n.ResolvedAsset = &asset
					n.URL = withBasePath(basePath, assetURL)
					n.Display = n.Label
					if n.Display == "" {
						n.Display = assetBaseName(asset.OutputPath)
					}
					current.assets[asset.OutputPath] = asset
					return ast.WalkSkipChildren, nil
				}
				n.UnavailableKind = "asset"
				n.Display = "Unavailable attachment"
				site.Diagnostics = append(site.Diagnostics, diagnostic(current, n, "unresolved-reference", "an embedded attachment is unavailable or not publishable", SeverityWarning))
			} else {
				if asset, assetURL, ok := resolveAsset(assets, current, n.Target); ok {
					n.Resolved = true
					n.ResolvedAsset = &asset
					n.URL = withBasePath(basePath, assetURL)
					n.Display = n.Label
					if n.Display == "" {
						n.Display = assetBaseName(asset.OutputPath)
					}
					current.assets[asset.OutputPath] = asset
				} else {
					n.Display = "Unavailable note"
					site.Diagnostics = append(site.Diagnostics, diagnostic(current, n, "unresolved-reference", "a note reference is missing, ambiguous, or not published", SeverityError))
				}
			}
			return ast.WalkSkipChildren, nil
		case *ast.Link:
			destination := string(n.Destination)
			if safeExternalDestination(destination) {
				return ast.WalkContinue, nil
			}
			if strings.HasPrefix(destination, "//") {
				n.Destination = nil
				addDiagnostic(site, current, n, "unsafe-link", "an unsafe link destination was removed")
				return ast.WalkContinue, nil
			}
			if strings.HasPrefix(destination, "#") {
				fragment := strings.TrimPrefix(destination, "#")
				if id := current.ids[normalizeKey(fragment)]; id != "" {
					n.Destination = []byte("#" + url.PathEscape(id))
					n.SetAttributeString("data-note-url", []byte(withBasePath(basePath, current.note.URL)))
				} else {
					n.Destination = nil
					addDiagnostic(site, current, n, "broken-heading", "a local heading reference is unavailable")
				}
				return ast.WalkContinue, nil
			}
			note, targetURL, ok := resolveNoteReference(registry, current, destination)
			if note != nil && !ok {
				replaceWithUnavailable(node, "Unavailable note")
				addDiagnostic(site, current, n, "broken-heading", "a note heading or block reference is unavailable")
				return ast.WalkSkipChildren, nil
			}
			if ok {
				urlPath := withBasePath(basePath, targetURL)
				n.Destination = []byte(urlPath)
				n.SetAttributeString("data-note-url", []byte(withBasePath(basePath, note.note.URL)))
				pending = append(pending, pendingRelationship{target: note, url: urlPath, kind: "link", node: n})
				return ast.WalkContinue, nil
			}
			if asset, assetURL, ok := resolveAsset(assets, current, destination); ok {
				current.assets[asset.OutputPath] = asset
				n.Destination = []byte(withBasePath(basePath, assetURL))
				return ast.WalkContinue, nil
			}
			replaceWithUnavailable(node, "Unavailable note")
			addDiagnostic(site, current, n, "unresolved-reference", "a link target is missing, ambiguous, or not published")
			return ast.WalkSkipChildren, nil
		case *ast.Image:
			destination := string(n.Destination)
			if safeExternalDestination(destination) {
				return ast.WalkSkipChildren, nil
			}
			if asset, assetURL, ok := resolveAsset(assets, current, destination); ok && isImageExtension(path.Ext(asset.OutputPath)) {
				current.assets[asset.OutputPath] = asset
				n.Destination = []byte(withBasePath(basePath, assetURL))
				return ast.WalkSkipChildren, nil
			}
			replaceWithUnavailable(node, "Unavailable attachment")
			site.Diagnostics = append(site.Diagnostics, diagnostic(current, n, "unresolved-reference", "an image is unavailable or not publishable", SeverityWarning))
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	if walkErr != nil {
		return walkErr
	}
	for _, relationship := range pending {
		label := plainTextChildren(relationship.node, current.source, false)
		context, heading := relationshipContext(current, relationship.node)
		addRelationship(current, relationship.target, label, relationship.url, relationship.kind, context, heading, basePath)
	}
	return walkErr
}

func relationshipContext(current *parsedNote, node ast.Node) (string, string) {
	var paragraph ast.Node
	for parent := node.Parent(); parent != nil; parent = parent.Parent() {
		if _, ok := parent.(*ast.Paragraph); ok {
			paragraph = parent
			break
		}
	}
	context := ""
	if paragraph != nil {
		context = plainTextChildren(paragraph, current.source, false)
	}
	context = truncateRunes(context, 200)
	heading := ""
	var active *ast.Heading
	_ = ast.Walk(current.root, func(candidate ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && candidate == node {
			if active != nil {
				heading = plainTextChildren(active, current.source, false)
			}
			return ast.WalkStop, nil
		}
		if entering {
			if value, ok := candidate.(*ast.Heading); ok {
				active = value
			}
		}
		return ast.WalkContinue, nil
	})
	return context, strings.Join(strings.Fields(heading), " ")
}

func truncateRunes(value string, limit int) string {
	runes := []rune(strings.Join(strings.Fields(value), " "))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

func addRelationship(source, target *parsedNote, label, targetURL, kind, context, heading, basePath string) {
	if target == nil || source == target {
		if source == target {
			source.note.Links = append(source.note.Links, Link{Target: source.note.RelativePath, Label: label, URL: targetURL, Kind: kind, Context: context, Heading: heading})
			source.note.Backlinks = append(source.note.Backlinks, Link{Target: source.note.RelativePath, Label: source.note.Title, URL: withBasePath(basePath, source.note.URL), Kind: kind, Context: context, Heading: heading})
		}
		return
	}
	source.note.Links = append(source.note.Links, Link{Target: target.note.RelativePath, Label: label, URL: targetURL, Kind: kind, Context: context, Heading: heading})
	target.note.Backlinks = append(target.note.Backlinks, Link{Target: source.note.RelativePath, Label: source.note.Title, URL: withBasePath(basePath, source.note.URL), Kind: kind, Context: context, Heading: heading})
}

func tagURL(value string) string {
	parts := strings.Split(value, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(strings.ToLower(part))
	}
	return "/tags/" + strings.Join(parts, "/") + "/"
}

func diagnostic(current *parsedNote, node ast.Node, code, message, severity string) Diagnostic {
	line := 0
	if node != nil && node.Pos() >= 0 && node.Pos() <= len(current.source) {
		line = current.lineOffset + bytes.Count(current.source[:node.Pos()], []byte("\n")) + 1
	}
	return Diagnostic{Path: current.note.RelativePath, Code: code, Message: message, Severity: severity, Line: line}
}

func addDiagnostic(site *Site, current *parsedNote, node ast.Node, code, message string) {
	site.Diagnostics = append(site.Diagnostics, diagnostic(current, node, code, message, SeverityError))
}

func replaceWithUnavailable(node ast.Node, value string) {
	parent := node.Parent()
	if parent != nil {
		parent.ReplaceChild(parent, node, ast.NewString([]byte(value)))
	}
}

func safeExternalDestination(destination string) bool {
	destination = strings.TrimSpace(destination)
	if destination == "" {
		return false
	}
	for _, r := range destination {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	u, err := url.Parse(destination)
	if err != nil {
		return false
	}
	if u.Scheme == "" {
		return strings.HasPrefix(destination, "https://") || strings.HasPrefix(destination, "http://") || strings.HasPrefix(destination, "mailto:") || strings.HasPrefix(destination, "tel:")
	}
	switch strings.ToLower(u.Scheme) {
	case "https", "http", "mailto", "tel":
		return true
	default:
		return false
	}
}

func resolveAsset(assets assetIndex, current *parsedNote, raw string) (Asset, string, bool) {
	filePart, _, _ := strings.Cut(strings.TrimSpace(raw), "#")
	filePart, _, _ = strings.Cut(filePart, "?")
	if filePart == "" {
		return Asset{}, "", false
	}
	filePart = strings.ReplaceAll(filePart, "\\", "/")
	if decoded, err := url.PathUnescape(filePart); err == nil {
		filePart = decoded
	}
	rootRelative := strings.HasPrefix(filePart, "/")
	filePart = strings.TrimPrefix(filePart, "/")
	if path.IsAbs(filePart) {
		return Asset{}, "", false
	}
	if !safeAssetExtension(path.Ext(filePart)) {
		return Asset{}, "", false
	}
	cleanInput := path.Clean(filePart)
	var candidates []string
	if !rootRelative && cleanInput != ".." && !strings.HasPrefix(cleanInput, "../") {
		candidates = append(candidates, path.Clean(path.Join(path.Dir(current.note.RelativePath), filePart)))
		for _, searchPath := range assets.dynamicPaths {
			candidates = append(candidates, path.Clean(path.Join(path.Dir(current.note.RelativePath), searchPath, filePart)))
		}
		for _, staticPath := range assets.staticPaths {
			joined := path.Clean(path.Join(staticPath, filePart))
			if strings.HasPrefix(joined, staticPath+"/") {
				candidates = append(candidates, joined)
			}
		}
	}
	if cleanInput != ".." && !strings.HasPrefix(cleanInput, "../") {
		candidates = append(candidates, cleanInput)
	}
	for _, candidate := range candidates {
		if candidate == ".." || strings.HasPrefix(candidate, "../") || hiddenPath(candidate) || matchesAny(assets.exclude, candidate) {
			continue
		}
		f, ok := assets.files[candidate]
		if !ok || f.info.Size() > maxAssetBytes {
			continue
		}
		output := path.Join("assets", "media", candidate)
		asset := Asset{SourcePath: filepath.Join(assets.root, filepath.FromSlash(candidate)), SourceRelativePath: candidate, OutputPath: output, identity: f.info, size: f.info.Size()}
		return asset, "/" + escapeURLPath(output), true
	}
	return Asset{}, "", false
}

func normalizeAssetSearchPaths(values []string) ([]string, error) {
	paths := make([]string, 0, len(values))
	for _, value := range values {
		normalized := strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
		clean := path.Clean(normalized)
		if normalized == "" || path.IsAbs(normalized) || (len(normalized) >= 2 && normalized[1] == ':') || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || hasParentAssetSegment(normalized) || hiddenPath(clean) {
			return nil, fmt.Errorf("asset search path %q must be a visible relative directory", value)
		}
		paths = append(paths, clean)
	}
	return paths, nil
}

func hasParentAssetSegment(value string) bool {
	for _, segment := range strings.Split(value, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}

func safeAssetExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".ico", ".pdf", ".mp3", ".ogg", ".wav", ".mp4", ".webm", ".txt", ".csv":
		return true
	default:
		return false
	}
}

func isImageExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".ico":
		return true
	default:
		return false
	}
}

func escapeURLPath(value string) string {
	parts := strings.Split(value, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func pathExtension(value string) string { return path.Ext(value) }
func assetBaseName(value string) string { return path.Base(value) }
