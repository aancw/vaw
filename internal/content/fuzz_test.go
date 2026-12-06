package content

import (
	"strings"
	"testing"
	"unicode"
)

// FuzzFrontmatterParser exercises untrusted YAML and delimiters with a small
// per-input budget so the fuzzer itself cannot turn a corpus entry into a
// multi-megabyte allocation.
func FuzzFrontmatterParser(f *testing.F) {
	for _, seed := range []string{
		"---\npublish: true\n---\n# Public",
		"---\n[unterminated\n---\nbody",
		"---\nfirst: yes\n---\n---\nsecond: no\n---",
		"plain markdown %% comment",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 64<<10 {
			t.Skip()
		}
		_, _, _ = parseFrontmatter([]byte(input), "publish")
	})
}

// FuzzCommentStripping covers arbitrary code fences and comment delimiters.
// The result is bounded by the input because stripping must never expand it.
func FuzzCommentStripping(f *testing.F) {
	for _, seed := range []string{
		"%%secret%% visible",
		"```invalid`\n%%secret%%\nend",
		"```go\n%% literal in code\n```\n%% remove %%",
		"`%% inline code %%`",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 64<<10 {
			t.Skip()
		}
		got := stripObsidianComments([]byte(input))
		if len(got) > len(input) {
			t.Fatalf("stripping expanded input: got %d bytes from %d", len(got), len(input))
		}
	})
}

// FuzzSlugSegment checks stable normalization and a restricted route alphabet.
func FuzzSlugSegment(f *testing.F) {
	for _, seed := range []string{"Résumé Notes", "京都/notes", "A--B", "", "ΟΣ"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 4096 {
			t.Skip()
		}
		slug := slugSegment(input)
		if slugSegment(slug) != slug {
			t.Fatalf("slug normalization is not stable: %q -> %q", slug, slugSegment(slug))
		}
		for _, r := range slug {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-') {
				t.Fatalf("unexpected route character %q in %q", r, slug)
			}
		}
		if strings.Contains(slug, "--") {
			t.Fatalf("adjacent separators in %q", slug)
		}
	})
}

func FuzzGlobCompiler(f *testing.F) {
	for _, seed := range []string{"**/*.md", "Private/**", "a?.md", "[bad"} {
		f.Add(seed, "Research/note.md")
	}
	f.Fuzz(func(t *testing.T, pattern, rel string) {
		if len(pattern) > 4096 || len(rel) > 4096 {
			t.Skip()
		}
		compiled, err := compileGlobs([]string{pattern})
		if err == nil {
			_ = matchesAny(compiled, rel)
		}
	})
}
