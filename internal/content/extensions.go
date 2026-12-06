package content

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var (
	kindHighlight         = ast.NewNodeKind("VaultWebHighlight")
	kindInlineTag         = ast.NewNodeKind("VaultWebInlineTag")
	kindInlineMath        = ast.NewNodeKind("VaultWebInlineMath")
	kindMathBlock         = ast.NewNodeKind("VaultWebMathBlock")
	kindCallout           = ast.NewNodeKind("VaultWebCallout")
	kindBlockAnchor       = ast.NewNodeKind("VaultWebBlockAnchor")
	kindTransclusionBlock = ast.NewNodeKind("VaultWebTransclusionBlock")
)

type Highlight struct{ ast.BaseInline }

func (*Highlight) Kind() ast.NodeKind { return kindHighlight }
func (n *Highlight) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

type InlineTag struct {
	ast.BaseInline
	Value string
	URL   string
}

func (*InlineTag) Kind() ast.NodeKind { return kindInlineTag }
func (n *InlineTag) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Value": n.Value}, nil)
}

type MathInline struct {
	ast.BaseInline
	Value   string
	Display bool
}

func (*MathInline) Kind() ast.NodeKind { return kindInlineMath }
func (n *MathInline) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Display": boolString(n.Display)}, nil)
}

type MathBlock struct {
	ast.BaseBlock
	Value  strings.Builder
	Closed bool
}

func (*MathBlock) Kind() ast.NodeKind { return kindMathBlock }
func (n *MathBlock) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Closed": boolString(n.Closed)}, nil)
}

type Callout struct {
	ast.BaseBlock
	KindName    string
	Title       string
	Collapsible bool
	Open        bool
}

func (*Callout) Kind() ast.NodeKind { return kindCallout }
func (n *Callout) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Type": n.KindName, "Title": n.Title}, nil)
}

type BlockAnchor struct {
	ast.BaseBlock
	ID string
}

func (*BlockAnchor) Kind() ast.NodeKind { return kindBlockAnchor }
func (n *BlockAnchor) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"ID": n.ID}, nil)
}

type TransclusionBlock struct {
	ast.BaseBlock
	Link *WikiLink
}

func (*TransclusionBlock) Kind() ast.NodeKind { return kindTransclusionBlock }
func (n *TransclusionBlock) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

type highlightDelimiter struct{}

func (highlightDelimiter) IsDelimiter(b byte) bool { return b == '=' }
func (highlightDelimiter) CanOpenCloser(open, close *parser.Delimiter) bool {
	return open.Char == close.Char && open.Length == 2 && close.Length == 2
}
func (highlightDelimiter) OnMatch(int) ast.Node { return &Highlight{} }

type highlightParser struct{}

func (highlightParser) Trigger() []byte { return []byte{'='} }
func (highlightParser) Parse(parent ast.Node, reader text.Reader, pc parser.Context) ast.Node {
	before := reader.PrecendingCharacter()
	line, segment := reader.PeekLine()
	delimiter := parser.ScanDelimiter(line, before, 2, highlightDelimiter{})
	if delimiter == nil || delimiter.OriginalLength != 2 {
		return nil
	}
	delimiter.Segment = segment.WithStop(segment.Start + delimiter.OriginalLength)
	reader.Advance(delimiter.OriginalLength)
	pc.PushDelimiter(delimiter)
	return delimiter
}
func (highlightParser) CloseBlock(ast.Node, parser.Context) {}

type inlineTagParser struct{}

func (inlineTagParser) Trigger() []byte { return []byte{'#'} }
func (inlineTagParser) Parse(_ ast.Node, reader text.Reader, _ parser.Context) ast.Node {
	before := reader.PrecendingCharacter()
	if before != 0 && !unicode.IsSpace(before) && !strings.ContainsRune("([{<,;!?:", before) {
		return nil
	}
	line, segment := reader.PeekLine()
	if len(line) < 2 || line[0] != '#' {
		return nil
	}
	value, length := scanTag(line[1:])
	if length == 0 || strings.HasSuffix(value, "/") {
		return nil
	}
	reader.Advance(length + 1)
	node := &InlineTag{Value: value}
	node.SetPos(segment.Start)
	return node
}

func scanTag(value []byte) (string, int) {
	end := 0
	segmentHasCharacter := false
	for end < len(value) {
		r, size := utf8.DecodeRune(value[end:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			segmentHasCharacter = true
			end += size
			continue
		}
		if r == '/' && segmentHasCharacter && end+size < len(value) {
			segmentHasCharacter = false
			end += size
			continue
		}
		break
	}
	if !segmentHasCharacter {
		return "", 0
	}
	return string(value[:end]), end
}

type inlineMathParser struct{}

func (inlineMathParser) Trigger() []byte { return []byte{'$'} }
func (inlineMathParser) Parse(_ ast.Node, reader text.Reader, _ parser.Context) ast.Node {
	line, segment := reader.PeekLine()
	if len(line) < 3 || line[0] != '$' {
		return nil
	}
	delimiter := 1
	if line[1] == '$' {
		delimiter = 2
	}
	end := -1
	for i := delimiter; i+delimiter <= len(line); i++ {
		if line[i] != '$' || (delimiter == 1 && i+1 < len(line) && line[i+1] == '$') {
			continue
		}
		if delimiter == 2 && (i+1 >= len(line) || line[i+1] != '$') {
			continue
		}
		if i == delimiter {
			return nil
		}
		end = i
		break
	}
	if end < 0 {
		return nil
	}
	value := string(line[delimiter:end])
	runes := []rune(value)
	if strings.TrimSpace(value) == "" || unicode.IsSpace(runes[0]) || unicode.IsSpace(runes[len(runes)-1]) {
		return nil
	}
	reader.Advance(end + delimiter)
	node := &MathInline{Value: value, Display: delimiter == 2}
	node.SetPos(segment.Start)
	return node
}

type mathBlockParser struct{}

func (mathBlockParser) Trigger() []byte { return []byte{'$'} }
func (mathBlockParser) Open(_ ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, _ := reader.PeekLine()
	start := pc.BlockOffset()
	if start < 0 || start >= len(line) {
		return nil, parser.NoChildren
	}
	line = line[start:]
	if !bytes.HasPrefix(line, []byte("$$")) {
		return nil, parser.NoChildren
	}
	value := strings.TrimSpace(string(line[2:]))
	node := &MathBlock{}
	if index := strings.Index(value, "$$"); index >= 0 && strings.TrimSpace(value[index+2:]) == "" {
		node.Value.WriteString(strings.TrimSpace(value[:index]))
		node.Closed = true
		reader.AdvanceToEOL()
		return node, parser.NoChildren
	}
	if value != "" {
		return nil, parser.NoChildren
	}
	reader.AdvanceToEOL()
	return node, parser.NoChildren
}
func (mathBlockParser) Continue(node ast.Node, reader text.Reader, _ parser.Context) parser.State {
	line, _ := reader.PeekLine()
	trimmed := strings.TrimSpace(string(line))
	block := node.(*MathBlock)
	if trimmed == "$$" {
		block.Closed = true
		reader.AdvanceToEOL()
		return parser.Close
	}
	if block.Value.Len() > 0 {
		block.Value.WriteByte('\n')
	}
	block.Value.Write(line)
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}
func (mathBlockParser) Close(ast.Node, text.Reader, parser.Context) {}
func (mathBlockParser) CanInterruptParagraph() bool                 { return true }
func (mathBlockParser) CanAcceptIndentedLine() bool                 { return false }

var blockIDPattern = regexp.MustCompile(`(?:^|\s)\^([A-Za-z0-9_-]{1,128})\s*$`)

// transformCallouts converts blockquotes that begin with an Obsidian callout
// marker into an inert AST node. Note-authored HTML is never trusted.
func transformCallouts(root ast.Node, source []byte) {
	var blocks []*ast.Blockquote
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if block, ok := node.(*ast.Blockquote); ok {
				blocks = append(blocks, block)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, block := range blocks {
		paragraph, ok := block.FirstChild().(*ast.Paragraph)
		if !ok || paragraph == nil || paragraph.Lines().Len() == 0 {
			continue
		}
		line := paragraph.Lines().At(0)
		value := string(line.Value(source))
		match := calloutMarker.FindStringSubmatchIndex(value)
		if match == nil || match[0] != 0 {
			continue
		}
		typeName := strings.ToLower(value[match[2]:match[3]])
		state := value[match[4]:match[5]]
		title := ""
		if match[6] >= 0 {
			title = strings.TrimSpace(value[match[6]:match[7]])
		}
		calloutType, defaultTitle := normalizeCalloutType(typeName)
		if calloutType == "" {
			calloutType, defaultTitle = "note", "Note"
		}
		if title == "" {
			title = defaultTitle
		}
		stripInlineRange(paragraph, source, line.Start+match[0], line.Start+match[1])
		for child := paragraph.FirstChild(); child != nil; {
			next := child.NextSibling()
			if value, ok := child.(*ast.Text); ok && value.Segment.Start == value.Segment.Stop {
				paragraph.RemoveChild(paragraph, value)
			}
			child = next
		}
		if paragraph.FirstChild() == nil {
			block.RemoveChild(block, paragraph)
		}
		callout := &Callout{KindName: calloutType, Title: title}
		if state == "+" || state == "-" {
			callout.Collapsible = true
			callout.Open = state == "+"
		}
		parent := block.Parent()
		if parent == nil {
			continue
		}
		parent.ReplaceChild(parent, block, callout)
		for child := block.FirstChild(); child != nil; {
			next := child.NextSibling()
			block.RemoveChild(block, child)
			callout.AppendChild(callout, child)
			child = next
		}
	}
}

func stripInlineRange(parent ast.Node, source []byte, start, end int) {
	for child := parent.FirstChild(); child != nil; {
		next := child.NextSibling()
		if value, ok := child.(*ast.Text); ok {
			segment := value.Segment
			if segment.Start < end && segment.Stop > start {
				switch {
				case segment.Start < start:
					value.Segment = text.NewSegment(segment.Start, start)
				case segment.Stop > end:
					value.Segment = text.NewSegment(end, segment.Stop)
				default:
					parent.RemoveChild(parent, value)
				}
			}
		}
		child = next
	}
}

func transformBlockTransclusions(root ast.Node) map[ast.Node]ast.Node {
	var paragraphs []*ast.Paragraph
	replacements := make(map[ast.Node]ast.Node)
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if paragraph, ok := node.(*ast.Paragraph); ok {
				paragraphs = append(paragraphs, paragraph)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, paragraph := range paragraphs {
		link, ok := paragraph.FirstChild().(*WikiLink)
		if !ok || link == nil || link.NextSibling() != nil || !link.Embed || !link.Resolved || link.TransclusionTarget == nil || link.EmbedFallback {
			continue
		}
		parent := paragraph.Parent()
		if parent == nil {
			continue
		}
		paragraph.RemoveChild(paragraph, link)
		block := &TransclusionBlock{Link: link}
		parent.ReplaceChild(parent, paragraph, block)
		replacements[paragraph] = block
	}
	return replacements
}

var calloutMarker = regexp.MustCompile(`^\[!([A-Za-z][A-Za-z0-9_-]{0,39})\]([+-]?)(?:[ \t]+([^\r\n]*))?`)

func normalizeCalloutType(value string) (string, string) {
	switch strings.ToLower(value) {
	case "note":
		return "note", "Note"
	case "info", "todo":
		if value == "todo" || strings.EqualFold(value, "todo") {
			return "todo", "To-do"
		}
		return "info", "Info"
	case "tip", "hint", "important", "success", "check", "done":
		return "tip", "Tip"
	case "warning", "caution", "attention":
		return "warning", "Warning"
	case "danger", "error", "failure", "fail", "missing":
		return "danger", "Warning"
	case "abstract", "summary", "tldr":
		return "abstract", "Summary"
	case "bug":
		return "bug", "Bug"
	case "example":
		return "example", "Example"
	case "quote", "cite":
		return "quote", "Quote"
	case "question", "help", "faq":
		return "question", "Question"
	default:
		if !safeClass(strings.ToLower(value)) {
			return "", ""
		}
		return strings.ToLower(value), value
	}
}
