package content

import (
	"strings"
	"testing"
)

func TestOpeningTitleKeepsFragmentAndEmbeddedHeading(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "Guide.md", "---\npublish: true\ntitle: Guide\n---\n# Guide\n\nOpening paragraph.\n\n## Install\n\nInstructions.\n")
	writeVaultFile(t, root, "Other.md", "---\npublish: true\n---\n[[Guide#Guide]]\n\n![[Guide]]\n")
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	guide := findNote(site, "Guide.md")
	if strings.Contains(guide.HTML, "<h1") || !strings.Contains(guide.HTML, `id="guide"`) || !strings.Contains(guide.HTML, "<h2") {
		t.Fatalf("opening title or section fragment incorrect: %s", guide.HTML)
	}
	other := findNote(site, "Other.md")
	if !strings.Contains(other.HTML, `href="/guide/#guide"`) || !strings.Contains(other.HTML, `<h1 id="embed-1-guide">Guide`) {
		t.Fatalf("incoming link or embedded heading lost: %s", other.HTML)
	}
}

func TestSearchTextSeparatesTableCellsAndBlocks(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", "---\npublish: true\n---\n# Commands\n\n| Command | Purpose |\n| --- | --- |\n| `build` | Generate output |\n| `check` | Validate notes |\n\n```sh\nvaw build\n```\n\nNext paragraph.\n")
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	text := findNote(site, "index.md").Text
	for _, want := range []string{"Command Purpose", "build Generate output", "check Validate notes", "vaw build Next paragraph."} {
		if !strings.Contains(text, want) {
			t.Errorf("missing word boundaries %q in %q", want, text)
		}
	}
}

func TestFilenameTitleMatchesSpacedOpeningHeading(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "getting-started.md", "---\npublish: true\n---\n# Getting started\n\nRead this introduction.\n")
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	note := findNote(site, "getting-started.md")
	if strings.Contains(note.HTML, "<h1") || !strings.Contains(note.HTML, `id="getting-started"`) {
		t.Fatalf("filename title duplicated: %s", note.HTML)
	}
}
