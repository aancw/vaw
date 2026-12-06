package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeVaultFile(t *testing.T, root, name, contents string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func findNote(site *Site, rel string) *Note {
	for _, note := range site.Notes {
		if note.RelativePath == rel {
			return note
		}
	}
	return nil
}

func TestLoadKeepsPrivateNotesOutOfPublicArtifacts(t *testing.T) {
	root := t.TempDir()
	index := strings.Join([]string{
		"---", "title: Start here", "publish: true", "---", "# Welcome", "",
		"See [[Public Note]] and [[PrivateNameSentinel|a secret label]].", "",
		"[root private link](/PrivateNameSentinel.md)", "",
		"# [PRIVATE_HEADING_LABEL_SENTINEL](PrivateNameSentinel.md)", "",
		"# [[PrivateNameSentinel|PRIVATE_WIKI_HEADING_SENTINEL]]", "",
		"[![PRIVATE_IMAGE_ALT_SENTINEL](images/private.svg)](Public%20Note.md)", "",
		"The literal `[[literal example]]` stays code.", "", "%% INLINE_COMMENT_SENTINEL %%", "",
		"```md", "[[literal example]]", "FENCED_COMMENT_SENTINEL %%", "```", "",
		"```invalid`", "%%INVALID_FENCE_COMMENT_SENTINEL%%", "tail", "",
	}, "\n")
	writeVaultFile(t, root, "index.md", index)
	writeVaultFile(t, root, "Public Note.md", "---\npublish: true\naliases: [Public Alias]\ntags: [research, obsidian/publishing]\n---\n## Details\nAvailable.\n")
	writeVaultFile(t, root, "PrivateNameSentinel.md", "---\ntitle: SECRET_TITLE_SENTINEL\naliases: [SECRET_ALIAS_SENTINEL]\npublish: false\n---\nPRIVATE_BODY_SENTINEL\n")
	writeVaultFile(t, root, "images/private.svg", `<svg onload="PRIVATE_IMAGE_ALT_SENTINEL"></svg>`)
	writeVaultFile(t, root, ".obsidian/config.md", "OBSIDIAN_CONFIG_SENTINEL")

	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(site.Notes) != 2 || site.Excluded != 1 {
		t.Fatalf("got %d public and %d excluded notes", len(site.Notes), site.Excluded)
	}
	public := findNote(site, "index.md")
	if public == nil {
		t.Fatal("index note missing")
	}
	if !strings.Contains(public.HTML, `href="/public-note/"`) {
		t.Fatalf("public wikilink was not resolved: %s", public.HTML)
	}
	if !strings.Contains(public.HTML, "Unavailable note") || strings.Contains(public.HTML, "a secret label") || strings.Contains(public.HTML, "PrivateNameSentinel") {
		t.Fatalf("private wikilink was not redacted: %s", public.HTML)
	}
	if !strings.Contains(public.HTML, "[[literal example]]") {
		t.Fatalf("wikilink in inline code was parsed: %s", public.HTML)
	}
	if !strings.Contains(public.HTML, "FENCED_COMMENT_SENTINEL") || !strings.Contains(public.HTML, "%%") {
		t.Fatalf("comments inside fenced code should remain literal: %s", public.HTML)
	}
	if strings.Contains(public.HTML, "INLINE_COMMENT_SENTINEL") || strings.Contains(public.Text, "INLINE_COMMENT_SENTINEL") {
		t.Fatalf("Obsidian comment leaked: %s", public.HTML)
	}
	allPublic := public.HTML + public.Text
	for _, sentinel := range []string{"PRIVATE_BODY_SENTINEL", "SECRET_TITLE_SENTINEL", "SECRET_ALIAS_SENTINEL", "PRIVATE_HEADING_LABEL_SENTINEL", "PRIVATE_WIKI_HEADING_SENTINEL", "PRIVATE_IMAGE_ALT_SENTINEL", "INVALID_FENCE_COMMENT_SENTINEL", "OBSIDIAN_CONFIG_SENTINEL"} {
		if strings.Contains(allPublic, sentinel) {
			t.Fatalf("private content leaked: %s", sentinel)
		}
	}
	for _, heading := range public.Headings {
		if strings.Contains(heading.Text, "PRIVATE") || strings.Contains(heading.ID, "PRIVATE") {
			t.Fatalf("private heading leaked in metadata: %+v", heading)
		}
	}
	linked := findNote(site, "Public Note.md")
	if len(public.Links) != 2 || len(linked.Backlinks) != 2 || linked.Backlinks[0].Target != "index.md" {
		t.Fatalf("public relationship was not built: links=%+v backlinks=%+v", public.Links, linked.Backlinks)
	}
	if strings.Contains(public.Links[1].Label, "PRIVATE_IMAGE_ALT_SENTINEL") {
		t.Fatalf("relationship label retained a private image alt: %+v", public.Links[1])
	}
	for _, relationship := range append(append([]Link(nil), public.Links...), public.Backlinks...) {
		for _, sentinel := range []string{"PRIVATE_IMAGE_ALT_SENTINEL", "PRIVATE_HEADING_LABEL_SENTINEL", "SECRET_TITLE_SENTINEL", "PrivateNameSentinel"} {
			if strings.Contains(relationship.Label+relationship.Context+relationship.Heading+relationship.URL, sentinel) {
				t.Fatalf("private content leaked through relationship metadata: %+v", relationship)
			}
		}
	}
	if !strings.Contains(linked.HTML, `id="details"`) {
		t.Fatalf("heading anchor missing: %s", linked.HTML)
	}
	if !strings.Contains(linked.HTML, `class="heading-anchor" href="#details"`) {
		t.Fatalf("heading does not expose a permalink: %s", linked.HTML)
	}
}

func TestLoadSafeMarkdownAndReferencedAssets(t *testing.T) {
	root := t.TempDir()
	markdown := strings.Join([]string{
		"---", "publish: true", "---", "# Safe", "", "[unsafe](javascript:alert%281%29)", "",
		"<script>RAW_HTML_SENTINEL</script>", "", "![safe](images/diagram.png)", "",
		"![blocked](images/active.svg)", "", "[traversal](../../private.txt)", "",
		"- [ ] Incomplete task", "- [x] Completed task", "",
		"```go", "package main", "func main() {}", "```", "",
	}, "\n")
	writeVaultFile(t, root, "index.md", markdown)
	writeVaultFile(t, root, "images/diagram.png", "png-data")
	writeVaultFile(t, root, "images/active.svg", `<svg onload="SVG_SENTINEL"></svg>`)
	writeVaultFile(t, root, "private.txt", "PRIVATE_ASSET_SENTINEL")

	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	note := findNote(site, "index.md")
	if note == nil {
		t.Fatal("index note missing")
	}
	for _, sentinel := range []string{"javascript:", "RAW_HTML_SENTINEL", "SVG_SENTINEL", "PRIVATE_ASSET_SENTINEL"} {
		if strings.Contains(note.HTML, sentinel) {
			t.Fatalf("unsafe or private content leaked: %s", sentinel)
		}
	}
	if !strings.Contains(note.HTML, `class="chroma"`) || !strings.Contains(note.HTML, `tabindex="0"`) {
		t.Fatalf("Go code block was not syntax-highlighted and keyboard-accessible: %s", note.HTML)
	}
	if !strings.Contains(note.HTML, `data-lang="go"`) {
		t.Fatalf("Go code block does not expose its language label: %s", note.HTML)
	}
	if !strings.Contains(note.HTML, `aria-label="Incomplete task"`) || !strings.Contains(note.HTML, `aria-label="Completed task"`) {
		t.Fatalf("task checkboxes lack accessible names: %s", note.HTML)
	}
	if len(site.Assets) != 1 || site.Assets[0].OutputPath != "assets/media/images/diagram.png" {
		t.Fatalf("unexpected asset set: %+v", site.Assets)
	}
	if !strings.Contains(note.HTML, "/assets/media/images/diagram.png") {
		t.Fatalf("asset link missing: %s", note.HTML)
	}
}

func TestLoadExclusionsAndImplicitMode(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "Public/Visible.md", "---\npublish: true\n---\nPublic body")
	writeVaultFile(t, root, "Public/Denied.md", "---\npublish: true\n---\nDenied body")
	writeVaultFile(t, root, "Private/Implicit.md", "Implicit private folder")
	writeVaultFile(t, root, "Draft.md", "Draft body")
	writeVaultFile(t, root, "OptOut.md", "---\npublish: false\n---\nOpt out")

	site, err := Load(Options{Vault: root, Mode: "implicit", Include: []string{"Public/**", "Draft.md", "OptOut.md"}, Exclude: []string{"Public/Denied.md"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(site.Notes) != 2 || site.Notes[0].RelativePath != "Draft.md" || site.Notes[1].RelativePath != "Public/Visible.md" {
		t.Fatalf("publishing policy mismatch: %+v", site.Notes)
	}
	if strings.Contains(site.Notes[0].HTML+site.Notes[0].Text, "Denied body") {
		t.Fatal("explicit exclude rule was ignored")
	}
}

func TestLoadResolvesAliasesHeadingAndVaultRootLinks(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", "---\npublish: true\n---\n# Home\n\n[[Manual#Setup]] and [root path](/Docs/Manual.md) and [[#Home]].\n")
	writeVaultFile(t, root, "Docs/Manual.md", "---\npublish: true\ntitle: Administration Guide\naliases: [Manual]\n---\n# Setup\nInstructions.\n")
	site, err := Load(Options{Vault: root, BasePath: "/knowledge/"})
	if err != nil {
		t.Fatal(err)
	}
	index := findNote(site, "index.md")
	if index == nil {
		t.Fatal("index note missing")
	}
	for _, want := range []string{`href="/knowledge/docs/manual/#setup"`, `href="/knowledge/#home"`} {
		if !strings.Contains(index.HTML, want) {
			t.Fatalf("expected resolved link %s in %s", want, index.HTML)
		}
	}
	if len(index.Links) != 3 {
		t.Fatalf("expected alias, vault-root and local links, got %+v", index.Links)
	}
}

func TestLoadRejectsSlugCollisionsAndSymlinkVault(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "Hello World.md", "---\npublish: true\n---\nA")
	writeVaultFile(t, root, "hello-world.md", "---\npublish: true\n---\nB")
	if _, err := Load(Options{Vault: root}); err == nil {
		t.Fatal("expected normalized slug collision")
	}

	link := filepath.Join(t.TempDir(), "vault-link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := Load(Options{Vault: link}); err == nil {
		t.Fatal("expected symlink vault rejection")
	}
}

func TestLoadRejectsCaseInsensitiveAssetCollisions(t *testing.T) {
	err := validateAssetPaths([]Asset{{OutputPath: "assets/media/A.png"}, {OutputPath: "assets/media/a.png"}})
	if err == nil || !strings.Contains(err.Error(), "case-insensitive") {
		t.Fatalf("expected case-insensitive asset collision error, got %v", err)
	}
}

func TestSlugForUnicodeNote(t *testing.T) {
	if got := slugForNote("Research/京都 Notes.md"); got != "research/京都-notes" {
		t.Fatalf("slug = %q", got)
	}
}
