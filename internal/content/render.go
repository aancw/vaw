package content

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark/ast"
	extensionast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

type siteRenderer struct {
	current  *parsedNote
	basePath string
	ctx      *renderContext
	renderer renderer.Renderer
}

type renderContext struct {
	root             *parsedNote
	site             *Site
	stack            []string
	prefixes         []string
	fragments        []map[string]bool
	notesByURL       map[string]*Note
	notesByPath      map[string]*Note
	basePath         string
	targetURLs       []string
	footnoteDefs     []map[int]bool
	nextPrefix       int
	usedBytes        int64
	renderedBytes    int64
	renderBuildDepth int
	maxDepth         int
	maxBytes         int64
}

var errExpandedContentLimit = errors.New("expanded content output limit exceeded")

type limitedBuffer struct {
	buffer bytes.Buffer
	limit  int64
}

func (b *limitedBuffer) Write(value []byte) (int, error) {
	if int64(len(value)) > b.limit-int64(b.buffer.Len()) {
		return 0, errExpandedContentLimit
	}
	return b.buffer.Write(value)
}

func (b *limitedBuffer) WriteString(value string) (int, error) {
	if int64(len(value)) > b.limit-int64(b.buffer.Len()) {
		return 0, errExpandedContentLimit
	}
	return b.buffer.WriteString(value)
}

func (b *limitedBuffer) WriteByte(value byte) error {
	if int64(b.buffer.Len()) >= b.limit {
		return errExpandedContentLimit
	}
	return b.buffer.WriteByte(value)
}

func (b *limitedBuffer) Bytes() []byte { return b.buffer.Bytes() }
func (b *limitedBuffer) Len() int      { return b.buffer.Len() }

func newSiteRenderer(current *parsedNote, basePath string, ctx *renderContext) *siteRenderer {
	return &siteRenderer{current: current, basePath: basePath, ctx: ctx}
}

func (r *siteRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindWikiLink, r.renderWikiLink)
	reg.Register(ast.KindFencedCodeBlock, r.renderCode)
	reg.Register(ast.KindCodeBlock, r.renderCode)
	reg.Register(extensionast.KindTaskCheckBox, r.renderTaskCheckBox)
	reg.Register(kindHighlight, r.renderHighlight)
	reg.Register(kindInlineTag, r.renderInlineTag)
	reg.Register(kindInlineMath, r.renderInlineMath)
	reg.Register(kindMathBlock, r.renderMathBlock)
	reg.Register(kindCallout, r.renderCallout)
	reg.Register(kindBlockAnchor, r.renderBlockAnchor)
	reg.Register(kindTransclusionBlock, r.renderTransclusionBlock)
	reg.Register(ast.KindHeading, r.renderHeading)
	reg.Register(ast.KindLink, r.renderMarkdownLink)
	reg.Register(extensionast.KindFootnoteLink, r.renderFootnoteLink)
}

func (r *siteRenderer) renderFootnoteLink(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	link := node.(*extensionast.FootnoteLink)
	index := strconv.Itoa(link.Index)
	prefix := ""
	if r.ctx != nil && len(r.ctx.prefixes) > 0 {
		prefix = r.ctx.prefixes[len(r.ctx.prefixes)-1]
	}
	href := "#" + prefix + "fn:" + index
	if r.ctx != nil && len(r.ctx.footnoteDefs) > 0 && !r.ctx.footnoteDefs[len(r.ctx.footnoteDefs)-1][link.Index] {
		href = r.ctx.targetURLs[len(r.ctx.targetURLs)-1] + "#fn:" + index
	}
	_, _ = w.WriteString(`<sup id="` + html.EscapeString(prefix) + `fnref`)
	if link.RefIndex > 0 {
		_, _ = w.WriteString(strconv.Itoa(link.RefIndex))
	}
	_, _ = w.WriteString(`:` + index + `"><a href="` + html.EscapeString(href) + `" class="footnote-ref" role="doc-noteref">` + index + `</a></sup>`)
	return ast.WalkContinue, nil
}

func (r *siteRenderer) renderTaskCheckBox(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	checkbox := node.(*extensionast.TaskCheckBox)
	if checkbox.IsChecked {
		_, _ = w.WriteString(`<input aria-label="Completed task" checked="" disabled="" type="checkbox">`)
	} else {
		_, _ = w.WriteString(`<input aria-label="Incomplete task" disabled="" type="checkbox">`)
	}
	return ast.WalkSkipChildren, nil
}

func (r *siteRenderer) renderWikiLink(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	link := node.(*WikiLink)
	if !link.Resolved {
		label := link.Display
		if label == "" {
			label = "Unavailable note"
		}
		_, _ = w.WriteString(`<span class="unavailable-reference">` + html.EscapeString(label) + `</span>`)
		return ast.WalkSkipChildren, nil
	}
	if link.ResolvedAsset != nil && link.Embed {
		asset := link.ResolvedAsset
		if isImageExtension(pathExtension(asset.OutputPath)) {
			alt := link.Display
			if alt == "" {
				alt = assetBaseName(asset.OutputPath)
			}
			_, _ = w.WriteString(`<img class="embedded-asset" src="` + html.EscapeString(link.URL) + `" alt="` + html.EscapeString(alt) + `" loading="lazy"` + dimensionAttributes(link.Width, link.Height) + `>`)
		} else if isAudioExtension(pathExtension(asset.OutputPath)) {
			_, _ = w.WriteString(`<audio class="embedded-asset" controls="" preload="none"><source src="` + html.EscapeString(link.URL) + `"></audio>`)
		} else if isVideoExtension(pathExtension(asset.OutputPath)) {
			_, _ = w.WriteString(`<video class="embedded-asset" controls="" preload="metadata"><source src="` + html.EscapeString(link.URL) + `"></video>`)
		} else {
			_, _ = w.WriteString(`<a class="embedded-asset" href="` + html.EscapeString(link.URL) + `">` + html.EscapeString(link.Display) + `</a>`)
		}
		return ast.WalkSkipChildren, nil
	}
	if link.Embed && link.TransclusionTarget != nil && !link.EmbedFallback {
		if err := r.renderTransclusion(w, link); err != nil {
			return ast.WalkStop, err
		}
		return ast.WalkSkipChildren, nil
	}
	display := link.Display
	if display == "" && link.ResolvedNote != nil {
		display = link.ResolvedNote.Title
	}
	class := "wikilink"
	if link.EmbedFallback {
		class += " embed-fallback"
	}
	dataURL := ""
	if link.ResolvedNote != nil {
		noteURL, _, _ := strings.Cut(link.URL, "#")
		dataURL = ` data-note-url="` + html.EscapeString(noteURL) + `"`
	}
	href := r.rebaseFragment(link.URL, link.ResolvedNote)
	_, _ = w.WriteString(`<a class="` + class + `" href="` + html.EscapeString(href) + `"` + dataURL + `>` + html.EscapeString(display) + `</a>`)
	return ast.WalkSkipChildren, nil
}

func (r *siteRenderer) renderMarkdownLink(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	link := node.(*ast.Link)
	if !entering {
		if value, ok := link.AttributeString("data-vaw-unavailable"); ok && value == true {
			_, _ = w.WriteString("</span>")
			return ast.WalkContinue, nil
		}
		_, _ = w.WriteString("</a>")
		return ast.WalkContinue, nil
	}
	href := string(link.Destination)
	dataURL := ""
	if value, ok := link.AttributeString("data-note-url"); ok {
		if noteURL, ok := value.([]byte); ok {
			dataURL = string(noteURL)
		}
	}
	if dataURL != "" {
		href = r.rebaseMarkdownFragment(href, dataURL)
	}
	if href == "" {
		link.SetAttributeString("data-vaw-unavailable", true)
		_, _ = w.WriteString(`<span class="unavailable-link">`)
		return ast.WalkContinue, nil
	}
	_, _ = w.WriteString(`<a href="` + html.EscapeString(href) + `"`)
	if dataURL != "" {
		_, _ = w.WriteString(` data-note-url="` + html.EscapeString(dataURL) + `"`)
	}
	if len(link.Title) > 0 {
		_, _ = w.WriteString(` title="` + html.EscapeString(string(link.Title)) + `"`)
	}
	_, _ = w.WriteString(">")
	return ast.WalkContinue, nil
}

func (r *siteRenderer) rebaseFragment(href string, target *Note) string {
	if target == nil || r.ctx == nil || len(r.ctx.prefixes) == 0 || len(r.ctx.stack) == 0 || target.RelativePath != r.ctx.stack[len(r.ctx.stack)-1] {
		return href
	}
	_, fragment, hasFragment := strings.Cut(href, "#")
	if !hasFragment {
		return href
	}
	return r.rebaseFragmentID(fragment)
}

func (r *siteRenderer) rebaseMarkdownFragment(href, dataURL string) string {
	if r.ctx == nil || len(r.ctx.prefixes) == 0 || len(r.ctx.stack) == 0 {
		return href
	}
	base, fragment, hasFragment := strings.Cut(href, "#")
	if !hasFragment {
		return href
	}
	if base == "" {
		base, _, _ = strings.Cut(dataURL, "#")
	}
	target := r.ctx.notesByURL[base]
	if target == nil || target.RelativePath != r.ctx.stack[len(r.ctx.stack)-1] {
		return href
	}
	return r.rebaseFragmentID(fragment)
}

func (r *siteRenderer) rebaseFragmentID(fragment string) string {
	decoded, err := url.PathUnescape(fragment)
	if err != nil {
		decoded = fragment
	}
	if len(r.ctx.fragments) == 0 || !r.ctx.fragments[len(r.ctx.fragments)-1][decoded] {
		if len(r.ctx.stack) > 0 {
			if target := r.ctx.notesByPath[r.ctx.stack[len(r.ctx.stack)-1]]; target != nil {
				return withBasePath(r.ctx.basePath, target.URL) + "#" + fragment
			}
		}
		return "#" + fragment
	}
	return "#" + url.PathEscape(r.ctx.prefixes[len(r.ctx.prefixes)-1]+decoded)
}

func (r *siteRenderer) renderCode(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	var code []byte
	var language string
	switch n := node.(type) {
	case *ast.FencedCodeBlock:
		code = n.Lines().Value(source)
		language = strings.ToLower(strings.TrimSpace(string(n.Language(source))))
	case *ast.CodeBlock:
		code = n.Lines().Value(source)
	default:
		return ast.WalkContinue, nil
	}
	if language == "mermaid" {
		_, _ = w.WriteString(`<pre class="mermaid" data-diagram="mermaid" tabindex="0"><code>` + html.EscapeString(string(code)) + `</code></pre>` + "\n")
		return ast.WalkSkipChildren, nil
	}
	if rendered, ok := highlight(code, language); ok {
		_, _ = w.Write(rendered)
		return ast.WalkSkipChildren, nil
	}
	_, _ = w.WriteString(`<pre tabindex="0"><code`)
	if language != "" && safeClass(language) {
		_, _ = w.WriteString(` class="language-` + html.EscapeString(language) + `"`)
	}
	_, _ = w.WriteString(`>` + html.EscapeString(string(code)) + `</code></pre>` + "\n")
	return ast.WalkSkipChildren, nil
}

func (r *siteRenderer) renderHighlight(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.WriteString("<mark>")
	} else {
		_, _ = w.WriteString("</mark>")
	}
	return ast.WalkContinue, nil
}

func (r *siteRenderer) renderInlineTag(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	tag := node.(*InlineTag)
	_, _ = w.WriteString(`<a class="inline-tag" href="` + html.EscapeString(tag.URL) + `">#` + html.EscapeString(tag.Value) + `</a>`)
	return ast.WalkSkipChildren, nil
}

func (r *siteRenderer) renderInlineMath(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	math := node.(*MathInline)
	mode := "inline"
	class := "math math-inline"
	if math.Display {
		mode, class = "display", "math math-display"
	}
	_, _ = w.WriteString(`<span class="` + class + `" data-math="` + mode + `">` + html.EscapeString(math.Value) + `</span>`)
	return ast.WalkSkipChildren, nil
}

func (r *siteRenderer) renderMathBlock(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	math := node.(*MathBlock)
	_, _ = w.WriteString(`<div class="math math-display" data-math="display">` + html.EscapeString(math.Value.String()) + `</div>` + "\n")
	return ast.WalkSkipChildren, nil
}

func (r *siteRenderer) renderCallout(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	callout := node.(*Callout)
	if entering {
		class := `callout callout-` + html.EscapeString(callout.KindName)
		if callout.Collapsible {
			open := ""
			if callout.Open {
				open = ` open=""`
			}
			_, _ = w.WriteString(`<details class="` + class + `" data-callout="` + html.EscapeString(callout.KindName) + `"` + open + `><summary>` + html.EscapeString(callout.Title) + `</summary>` + "\n")
		} else {
			_, _ = w.WriteString(`<aside class="` + class + `" data-callout="` + html.EscapeString(callout.KindName) + `" aria-label="` + html.EscapeString(callout.Title) + `"><div class="callout-title">` + html.EscapeString(callout.Title) + `</div>` + "\n")
		}
		return ast.WalkContinue, nil
	}
	if callout.Collapsible {
		_, _ = w.WriteString("</details>\n")
	} else {
		_, _ = w.WriteString("</aside>\n")
	}
	return ast.WalkContinue, nil
}

func (r *siteRenderer) renderBlockAnchor(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		anchor := node.(*BlockAnchor)
		id := anchor.ID
		if r.ctx != nil && len(r.ctx.prefixes) > 0 {
			id = r.ctx.prefixes[len(r.ctx.prefixes)-1] + id
		}
		_, _ = w.WriteString(`<span class="block-anchor" id="` + html.EscapeString(id) + `" aria-hidden="true"></span>` + "\n")
	}
	return ast.WalkSkipChildren, nil
}

func (r *siteRenderer) renderHeading(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	heading := node.(*ast.Heading)
	// The page shell supplies the title. Keep its original fragment available
	// for incoming links, but do not print the same title twice. Embedded notes
	// retain their headings, including when embedding the root note recursively.
	if r.current != nil && node.Parent() == r.current.root && node.PreviousSibling() == nil && heading.Level == 1 &&
		(r.ctx == nil || len(r.ctx.prefixes) == 0) && MatchesTitleHeading(r.current.note.Title, plainTextChildren(heading, source, false)) {
		if entering {
			id, _ := heading.AttributeString("id")
			_, _ = w.WriteString(`<span class="block-anchor" id="` + html.EscapeString(fmt.Sprint(id)) + `" aria-hidden="true"></span>` + "\n")
		}
		return ast.WalkSkipChildren, nil
	}
	if entering {
		idValue, _ := heading.AttributeString("id")
		id, _ := idValue.(string)
		if r.ctx != nil && len(r.ctx.prefixes) > 0 {
			id = r.ctx.prefixes[len(r.ctx.prefixes)-1] + id
		}
		_, _ = w.WriteString("<h" + strconv.Itoa(heading.Level) + ` id="` + html.EscapeString(id) + `">`)
		return ast.WalkContinue, nil
	}
	idValue, _ := heading.AttributeString("id")
	id, _ := idValue.(string)
	if r.ctx != nil && len(r.ctx.prefixes) > 0 {
		id = r.ctx.prefixes[len(r.ctx.prefixes)-1] + id
	}
	if id != "" {
		_, _ = w.WriteString(`<a class="heading-anchor" href="#` + html.EscapeString(id) + `" aria-label="Link to this section">#</a>`)
	}
	_, _ = w.WriteString("</h" + strconv.Itoa(heading.Level) + ">\n")
	return ast.WalkContinue, nil
}

func (r *siteRenderer) renderTransclusion(w util.BufWriter, link *WikiLink) error {
	if r.ctx == nil || r.renderer == nil || link.TransclusionTarget == nil {
		return fmt.Errorf("transclusion renderer is unavailable")
	}
	target := link.TransclusionTarget
	depth := len(r.ctx.stack) - 1
	if depth >= r.ctx.maxDepth {
		return r.transclusionFailure(w, "transclusion-depth", "a note embed exceeded the configured nesting depth")
	}
	for _, path := range r.ctx.stack {
		if path == target.note.RelativePath {
			return r.transclusionFailure(w, "transclusion-cycle", "a circular note embed was suppressed")
		}
	}
	selection := link.TransclusionNodes
	size := transclusionSourceBytes(target, selection)
	if size < 0 || r.ctx.usedBytes > r.ctx.maxBytes-size {
		return r.transclusionFailure(w, "transclusion-size", "note embeds exceeded the configured expanded content limit")
	}
	priorRawBytes := r.ctx.usedBytes
	r.ctx.usedBytes += size
	outermost := r.ctx.renderBuildDepth == 0
	r.ctx.renderBuildDepth++
	r.ctx.stack = append(r.ctx.stack, target.note.RelativePath)
	r.ctx.nextPrefix++
	r.ctx.prefixes = append(r.ctx.prefixes, fmt.Sprintf("embed-%d-", r.ctx.nextPrefix))
	r.ctx.fragments = append(r.ctx.fragments, selectedFragments(target, selection))
	r.ctx.targetURLs = append(r.ctx.targetURLs, withBasePath(r.basePath, target.note.URL))
	r.ctx.footnoteDefs = append(r.ctx.footnoteDefs, selectedFootnoteDefinitions(target, selection))
	completed := false
	defer func() {
		r.ctx.stack = r.ctx.stack[:len(r.ctx.stack)-1]
		r.ctx.prefixes = r.ctx.prefixes[:len(r.ctx.prefixes)-1]
		r.ctx.fragments = r.ctx.fragments[:len(r.ctx.fragments)-1]
		r.ctx.targetURLs = r.ctx.targetURLs[:len(r.ctx.targetURLs)-1]
		r.ctx.footnoteDefs = r.ctx.footnoteDefs[:len(r.ctx.footnoteDefs)-1]
		r.ctx.renderBuildDepth--
		if !completed {
			r.ctx.usedBytes = priorRawBytes
		}
	}()
	out := &limitedBuffer{limit: r.ctx.maxBytes}
	if _, err := out.WriteString(`<details class="transclusion" open="" data-source-url="` + html.EscapeString(withBasePath(r.basePath, target.note.URL)) + `"><summary class="transclusion-source"><a href="` + html.EscapeString(withBasePath(r.basePath, target.note.URL)) + `">` + html.EscapeString(target.note.Title) + `</a></summary>` + "\n"); err != nil {
		return r.transclusionFailure(w, "transclusion-size", "rendered note embeds exceeded the configured output limit")
	}
	nodes := selection
	if nodes == nil {
		nodes = []ast.Node{target.root}
	}
	for _, selected := range nodes {
		if err := r.renderer.Render(out, target.source, selected); err != nil {
			if errors.Is(err, errExpandedContentLimit) {
				return r.transclusionFailure(w, "transclusion-size", "rendered note embeds exceeded the configured output limit")
			}
			return fmt.Errorf("render note transclusion: %w", err)
		}
	}
	if _, err := out.WriteString("</details>\n"); err != nil {
		return r.transclusionFailure(w, "transclusion-size", "rendered note embeds exceeded the configured output limit")
	}
	if outermost && r.ctx.renderedBytes > r.ctx.maxBytes-int64(out.Len()) {
		return r.transclusionFailure(w, "transclusion-size", "expanded rendered content exceeded the configured output limit")
	}
	if _, err := w.Write(out.Bytes()); err != nil {
		return err
	}
	if outermost {
		r.ctx.renderedBytes += int64(out.Len())
	}
	completed = true
	return nil
}

func selectedFootnoteDefinitions(target *parsedNote, nodes []ast.Node) map[int]bool {
	definitions := make(map[int]bool)
	if target == nil {
		return definitions
	}
	if nodes == nil {
		nodes = []ast.Node{target.root}
	}
	for _, root := range nodes {
		_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering {
				if footnote, ok := node.(*extensionast.Footnote); ok && footnote.Index > 0 {
					definitions[footnote.Index] = true
				}
			}
			return ast.WalkContinue, nil
		})
	}
	return definitions
}

func selectedFragments(target *parsedNote, nodes []ast.Node) map[string]bool {
	fragments := make(map[string]bool)
	if target == nil {
		return fragments
	}
	if nodes == nil {
		nodes = []ast.Node{target.root}
	}
	for _, root := range nodes {
		_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			switch n := node.(type) {
			case *ast.Heading:
				value, _ := n.AttributeString("id")
				if id, ok := value.(string); ok && id != "" {
					fragments[id] = true
				}
			case *BlockAnchor:
				fragments[n.ID] = true
			}
			return ast.WalkContinue, nil
		})
	}
	return fragments
}

func (r *siteRenderer) renderTransclusionBlock(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	block := node.(*TransclusionBlock)
	if err := r.renderTransclusion(w, block.Link); err != nil {
		return ast.WalkStop, err
	}
	return ast.WalkSkipChildren, nil
}

func (r *siteRenderer) transclusionFailure(w util.BufWriter, code, message string) error {
	if r.ctx != nil {
		addDiagnostic(r.ctx.site, r.ctx.root, nil, code, message)
	}
	_, _ = w.WriteString(`<p class="transclusion-unavailable">Embedded content is unavailable.</p>` + "\n")
	return nil
}

func transclusionSourceBytes(target *parsedNote, nodes []ast.Node) int64 {
	if target == nil {
		return -1
	}
	if nodes == nil {
		return int64(len(target.source))
	}
	start, stop := len(target.source), 0
	for _, node := range nodes {
		_ = ast.Walk(node, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			lines, ok := blockLines(child)
			if !ok || lines.Len() == 0 {
				return ast.WalkContinue, nil
			}
			first := lines.At(0).Start
			last := lines.At(lines.Len() - 1).Stop
			if first < start {
				start = first
			}
			if last > stop {
				stop = last
			}
			return ast.WalkContinue, nil
		})
	}
	if stop < start || stop == 0 {
		return int64(len(target.source))
	}
	return int64(stop - start)
}

func extractExpandedPlainText(root *parsedNote, source []byte, maxDepth int, maxBytes int64, _ *Site) string {
	var b strings.Builder
	stack := []string{root.note.RelativePath}
	used := int64(0)
	var walk func(*parsedNote, ast.Node, []byte)
	var expand func(*WikiLink)
	walk = func(current *parsedNote, tree ast.Node, currentSource []byte) {
		_ = ast.Walk(tree, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			switch node.(type) {
			case *ast.Heading, *ast.Paragraph, *ast.Blockquote, *ast.ListItem, *ast.FencedCodeBlock, *ast.CodeBlock, *MathBlock, *Callout, *TransclusionBlock, *extensionast.TableCell:
				b.WriteByte(' ')
			}
			switch n := node.(type) {
			case *ast.Text:
				b.Write(n.Segment.Value(currentSource))
				if n.SoftLineBreak() || n.HardLineBreak() {
					b.WriteByte(' ')
				}
			case *ast.String:
				b.Write(n.Value)
			case *ast.CodeSpan:
				b.Write(n.Text(currentSource))
				return ast.WalkSkipChildren, nil
			case *ast.FencedCodeBlock:
				b.Write(n.Lines().Value(currentSource))
				return ast.WalkSkipChildren, nil
			case *ast.CodeBlock:
				b.Write(n.Lines().Value(currentSource))
				return ast.WalkSkipChildren, nil
			case *WikiLink:
				if n.Embed && n.TransclusionTarget != nil && !n.EmbedFallback {
					expand(n)
					return ast.WalkSkipChildren, nil
				}
				if n.Display != "" {
					b.WriteString(n.Display)
				} else if n.ResolvedNote != nil {
					b.WriteString(n.ResolvedNote.Title)
				} else if n.ResolvedAsset != nil {
					b.WriteString(assetBaseName(n.ResolvedAsset.OutputPath))
				} else {
					b.WriteString("Unavailable note")
				}
				return ast.WalkSkipChildren, nil
			case *TransclusionBlock:
				if n.Link != nil {
					expand(n.Link)
				}
				return ast.WalkSkipChildren, nil
			case *InlineTag:
				b.WriteByte('#')
				b.WriteString(n.Value)
				return ast.WalkSkipChildren, nil
			case *MathInline:
				b.WriteString(n.Value)
				return ast.WalkSkipChildren, nil
			case *MathBlock:
				b.WriteString(n.Value.String())
				return ast.WalkSkipChildren, nil
			case *Callout:
				b.WriteString(n.Title)
				b.WriteByte(' ')
			case *BlockAnchor:
				return ast.WalkSkipChildren, nil
			case *ast.Image:
				b.Write(n.Text(currentSource))
				return ast.WalkSkipChildren, nil
			}
			return ast.WalkContinue, nil
		})
	}
	expand = func(link *WikiLink) {
		target := link.TransclusionTarget
		if target == nil {
			return
		}
		valid := len(stack)-1 < maxDepth
		for _, path := range stack {
			if path == target.note.RelativePath {
				valid = false
				break
			}
		}
		selection := link.TransclusionNodes
		size := transclusionSourceBytes(target, selection)
		if size < 0 || used > maxBytes-size {
			valid = false
		}
		if !valid {
			b.WriteString("Embedded content unavailable")
			return
		}
		used += size
		stack = append(stack, target.note.RelativePath)
		nodes := selection
		if nodes == nil {
			nodes = []ast.Node{target.root}
		}
		for _, selected := range nodes {
			walk(target, selected, target.source)
		}
		stack = stack[:len(stack)-1]
	}
	walk(root, root.root, source)
	return strings.Join(strings.Fields(b.String()), " ")
}

func dimensionAttributes(width, height int) string {
	var out strings.Builder
	if width > 0 && width <= 4096 {
		out.WriteString(` width="` + strconv.Itoa(width) + `"`)
	}
	if height > 0 && height <= 4096 {
		out.WriteString(` height="` + strconv.Itoa(height) + `"`)
	}
	return out.String()
}

func isAudioExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mp3", ".ogg", ".wav":
		return true
	default:
		return false
	}
}

func isVideoExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mp4", ".webm":
		return true
	default:
		return false
	}
}

func highlight(code []byte, language string) ([]byte, bool) {
	if language == "" || len(code) > defaultMaxFileBytes {
		return nil, false
	}
	lexer := lexers.Get(language)
	if lexer == nil {
		return nil, false
	}
	iterator, err := lexer.Tokenise(nil, string(code))
	if err != nil {
		return nil, false
	}
	formatter := chromahtml.New(chromahtml.WithClasses(true), chromahtml.WithPreWrapper(keyboardPreWrapper{}))
	var out bytes.Buffer
	style := styles.Get("github")
	if style == nil {
		style = styles.Fallback
	}
	if err := formatter.Format(&out, style, iterator); err != nil {
		return nil, false
	}
	rendered := out.Bytes()
	if label, ok := codeLanguageLabel(language); ok {
		rendered = bytes.Replace(rendered, []byte(`<pre tabindex="0"`), []byte(`<pre tabindex="0" data-lang="`+label+`"`), 1)
	}
	return rendered, true
}

// codeLanguageLabel limits the fence info string to characters that are safe in
// an HTML attribute and useful as a short language badge.
func codeLanguageLabel(language string) (string, bool) {
	if language == "" || len(language) > 24 {
		return "", false
	}
	for _, r := range language {
		if r == '+' || r == '#' || r == '.' || r == '-' || r == '_' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			continue
		}
		return "", false
	}
	return language, true
}

type keyboardPreWrapper struct{}

func (keyboardPreWrapper) Start(code bool, styleAttr string) string {
	if code {
		return `<pre tabindex="0"` + styleAttr + `><code>`
	}
	return `<pre tabindex="0"` + styleAttr + `>`
}

func (keyboardPreWrapper) End(code bool) string {
	if code {
		return `</code></pre>`
	}
	return `</pre>`
}

func safeClass(value string) bool {
	for _, r := range value {
		if !(r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}

func indexHeadings(root *ast.Document, source []byte, current *parsedNote, registry noteRegistry) (map[string]string, []Heading) {
	ids := make(map[string]string)
	counts := make(map[string]int)
	var headings []Heading
	for key := range current.blockNodes {
		ids[key] = key
		ids[normalizeKey("^"+key)] = key
	}
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		heading, ok := node.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}
		value := publicHeadingText(heading, source, current, registry)
		id := slugSegment(value)
		if id == "" {
			id = "section"
		}
		counts[id]++
		if counts[id] > 1 {
			id += "-" + strconv.Itoa(counts[id])
		}
		heading.SetAttributeString("id", id)
		headings = append(headings, Heading{Level: heading.Level, Text: value, ID: id})
		ids[normalizeKey(value)] = id
		ids[normalizeKey(id)] = id
		current.headingNodes[normalizeKey(value)] = heading
		current.headingNodes[normalizeKey(id)] = heading
		return ast.WalkContinue, nil
	})
	return ids, headings
}

func publicHeadingText(root ast.Node, source []byte, current *parsedNote, registry noteRegistry) string {
	var b strings.Builder
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.Text:
			b.Write(n.Segment.Value(source))
			if n.SoftLineBreak() || n.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(n.Value)
		case *ast.CodeSpan:
			b.Write(n.Text(source))
			return ast.WalkSkipChildren, nil
		case *ast.Link:
			destination := string(n.Destination)
			if safeExternalDestination(destination) {
				return ast.WalkContinue, nil
			}
			pathPart, _, _ := strings.Cut(destination, "#")
			target, _, ok := resolveNoteReference(registry, current, pathPart)
			if ok && target != nil {
				return ast.WalkContinue, nil
			}
			b.WriteString("Unavailable note")
			return ast.WalkSkipChildren, nil
		case *WikiLink:
			pathPart, _, _ := strings.Cut(n.Target, "#")
			target, _, ok := resolveNoteReference(registry, current, pathPart)
			if ok && target != nil {
				if n.Label != "" {
					b.WriteString(n.Label)
				} else {
					b.WriteString(target.note.Title)
				}
			} else if n.Embed {
				b.WriteString("Unavailable attachment")
			} else {
				b.WriteString("Unavailable note")
			}
			return ast.WalkSkipChildren, nil
		case *ast.Image:
			b.Write(n.Text(source))
			return ast.WalkSkipChildren, nil
		case *InlineTag:
			b.WriteByte('#')
			b.WriteString(n.Value)
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(b.String()), " ")
}

func refreshHeadingText(note *Note, root ast.Node, source []byte) {
	var headings []Heading
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		heading, ok := node.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}
		idValue, _ := heading.AttributeString("id")
		id, _ := idValue.(string)
		headings = append(headings, Heading{Level: heading.Level, Text: plainTextChildren(heading, source, false), ID: id})
		return ast.WalkContinue, nil
	})
	note.Headings = headings
}

func extractPlainText(root *ast.Document, source []byte) string {
	return plainTextChildren(root, source, false)
}

func plainTextChildren(root ast.Node, source []byte, heading bool) string {
	var b strings.Builder
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node.(type) {
		case *ast.Heading, *ast.Paragraph, *ast.ListItem, *ast.FencedCodeBlock, *ast.CodeBlock, *extensionast.TableCell:
			b.WriteByte(' ')
		}
		switch n := node.(type) {
		case *ast.Text:
			b.Write(n.Segment.Value(source))
			if n.SoftLineBreak() || n.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(n.Value)
		case *ast.CodeSpan:
			b.Write(n.Text(source))
			return ast.WalkSkipChildren, nil
		case *ast.FencedCodeBlock:
			b.Write(n.Lines().Value(source))
			return ast.WalkSkipChildren, nil
		case *ast.CodeBlock:
			b.Write(n.Lines().Value(source))
			return ast.WalkSkipChildren, nil
		case *InlineTag:
			b.WriteByte('#')
			b.WriteString(n.Value)
			return ast.WalkSkipChildren, nil
		case *MathInline:
			b.WriteString(n.Value)
			return ast.WalkSkipChildren, nil
		case *MathBlock:
			b.WriteString(n.Value.String())
			return ast.WalkSkipChildren, nil
		case *Callout:
			b.WriteString(n.Title)
			b.WriteByte(' ')
		case *BlockAnchor:
			return ast.WalkSkipChildren, nil
		case *ast.Link:
			if heading {
				b.WriteString("Linked content")
				return ast.WalkSkipChildren, nil
			}
		case *WikiLink:
			if heading {
				b.WriteString("Linked content")
			} else if n.Display != "" {
				b.WriteString(n.Display)
			} else if n.Resolved && n.ResolvedNote != nil {
				b.WriteString(n.ResolvedNote.Title)
			} else if n.Resolved && n.ResolvedAsset != nil {
				b.WriteString(assetBaseName(n.ResolvedAsset.OutputPath))
			} else if heading {
				b.WriteString("Linked note")
			} else {
				b.WriteString("Unavailable note")
			}
			return ast.WalkSkipChildren, nil
		case *ast.Image:
			if heading {
				b.WriteString("Linked image")
				return ast.WalkSkipChildren, nil
			}
			return ast.WalkContinue, nil
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(b.String()), " ")
}
