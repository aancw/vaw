package content

import (
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var kindWikiLink = ast.NewNodeKind("VaultWebWikiLink")

// WikiLink is the AST representation of Obsidian [[wikilinks]] and ![[embeds]].
// Resolved fields are populated in the registry pass before HTML rendering.
type WikiLink struct {
	ast.BaseInline
	Target string
	Label  string
	Embed  bool
	Width  int
	Height int

	URL                string
	Display            string
	Resolved           bool
	ResolvedNote       *Note
	TransclusionTarget *parsedNote
	TransclusionNodes  []ast.Node
	ResolvedAsset      *Asset
	EmbedFallback      bool
	UnavailableKind    string
}

func (n *WikiLink) Kind() ast.NodeKind { return kindWikiLink }
func (n *WikiLink) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Target": n.Target, "Embed": boolString(n.Embed)}, nil)
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

type wikiParser struct{}

func (wikiParser) Trigger() []byte { return []byte{'[', '!'} }
func (wikiParser) Parse(parent ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	start := 0
	embed := false
	if len(line) >= 3 && string(line[:3]) == "![[" {
		start = 3
		embed = true
	} else if len(line) >= 2 && string(line[:2]) == "[[" {
		start = 2
	} else {
		return nil
	}
	end := strings.Index(string(line[start:]), "]]")
	if end < 0 || end > 4096 {
		return nil
	}
	raw := strings.TrimSpace(string(line[start : start+end]))
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return nil
	}
	target, label, hasLabel := strings.Cut(raw, "|")
	target = strings.TrimSpace(target)
	if target == "" {
		return nil
	}
	label = strings.TrimSpace(label)
	if !hasLabel || label == "" {
		label = ""
	}
	width, height := 0, 0
	if embed {
		dimension := false
		width, height, dimension = parseImageDimensions(label)
		if dimension {
			label = ""
		}
	}
	_, segment := block.Position()
	node := &WikiLink{Target: target, Label: label, Embed: embed, Width: width, Height: height}
	node.SetPos(segment.Start)
	block.Advance(start + end + 2)
	return node
}

func parseImageDimensions(value string) (width, height int, ok bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, 0, false
	}
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == 'x' || r == 'X' || r == '×' })
	if len(parts) < 1 || len(parts) > 2 {
		return 0, 0, false
	}
	for _, part := range parts {
		if part == "" || len(part) > 4 {
			return 0, 0, false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, 0, false
			}
		}
	}
	w, err := strconv.Atoi(parts[0])
	if err != nil || w < 1 || w > 4096 {
		return 0, 0, false
	}
	if len(parts) == 1 {
		return w, 0, true
	}
	h, err := strconv.Atoi(parts[1])
	if err != nil || h < 1 || h > 4096 {
		return 0, 0, false
	}
	return w, h, true
}
