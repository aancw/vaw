package content

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestAdvancedMarkdownMetadataAndCallouts(t *testing.T) {
	root := t.TempDir()
	markdown := strings.Join([]string{
		"---", "publish: true", "title: Advanced", "slug: custom/advanced", "created: 2026-01-02",
		"updated: 2026-01-03T04:05:06Z", "noindex: true", "tags: [Research/Notes]", "---",
		"# A ==highlighted== heading #Inline/Tag", "", "> [!WARNING]- Custom warning title", "> Warning body.", ">",
		"> > [!TIP]+ Nested tip", "> > Nested body.", "", "```mermaid", "graph TD",
		`  A["<script>alert(1)</script>"] --> B`, "```", "", "Inline math $x^2 + 1$.", "", "$$", `\frac{1}{2}`, "$$", "",
	}, "\n")
	writeVaultFile(t, root, "index.md", markdown)
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	note := findNote(site, "index.md")
	if note == nil {
		t.Fatal("note missing")
	}
	if note.Slug != "custom/advanced" || note.URL != "/custom/advanced/" || note.Created != "2026-01-02" || note.Updated != "2026-01-03" || note.UpdatedAt != "2026-01-03T04:05:06Z" || !note.NoIndex {
		t.Fatalf("metadata not extracted correctly: %+v", note)
	}
	if !containsAll(note.Tags, "Research/Notes", "Inline/Tag") {
		t.Fatalf("frontmatter and inline tags were not indexed: %+v", note.Tags)
	}
	for _, want := range []string{
		`<mark>highlighted</mark>`,
		`href="/tags/inline/tag/"`,
		`<details class="callout callout-warning"`,
		`<summary>Custom warning title</summary>`,
		`<details class="callout callout-tip"`,
		`<summary>Nested tip</summary>`,
		`data-diagram="mermaid"`,
		`&lt;script&gt;alert(1)&lt;/script&gt;`,
		`data-math="inline"`,
		`data-math="display"`,
	} {
		if !strings.Contains(note.HTML, want) {
			t.Errorf("expected %q in rendered HTML: %s", want, note.HTML)
		}
	}
	if strings.Contains(note.HTML, "<script>") {
		t.Fatalf("diagram source became active HTML: %s", note.HTML)
	}
	if !strings.Contains(note.Text, "x^2 + 1") || !strings.Contains(note.Text, "Nested body") {
		t.Fatalf("search text omitted math or nested callout content: %q", note.Text)
	}
}

func TestUnresolvedAttachmentDiagnosticIncludesSourceLine(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", "---\npublish: true\n---\n# Home\n\n![[missing.png]]\n\n![missing](missing-too.png)\n")
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(site.Diagnostics) != 2 {
		t.Fatalf("expected two unresolved image diagnostics, got %+v", site.Diagnostics)
	}
	for i, expectedLine := range []int{6, 8} {
		diagnostic := site.Diagnostics[i]
		if diagnostic.Path != "index.md" || diagnostic.Line != expectedLine || diagnostic.SeverityLevel() != SeverityWarning {
			t.Fatalf("diagnostic location or severity is wrong: %+v", diagnostic)
		}
	}
}

func TestTransclusionHeadingBlockNestingAndPrivacy(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", `---
publish: true
---
# Home

![[Target#Section]]

![[Target#Section]]

![[Private note|PRIVATE_EMBED_LABEL_SENTINEL]]
`)
	writeVaultFile(t, root, "Target.md", `---
publish: true
---
Outside section TARGET_OUTSIDE_SENTINEL
# Section
Section start and [[Leaf]] and [[#Subsection]] and [block link](Leaf#^detail).

![[Leaf#^detail]]
## Subsection
Nested section body.
# Next
After section TARGET_AFTER_SENTINEL
`)
	writeVaultFile(t, root, "Leaf.md", `---
publish: true
---
Leaf public detail. ^detail
`)
	writeVaultFile(t, root, "Private note.md", "---\npublish: false\n---\nPRIVATE_EMBED_BODY_SENTINEL\n")
	site, err := Load(Options{Vault: root, BasePath: "/kb/"})
	if err != nil {
		t.Fatal(err)
	}
	index := findNote(site, "index.md")
	if index == nil {
		t.Fatal("index note missing")
	}
	for _, want := range []string{`<details class="transclusion" open=""`, `<summary class="transclusion-source">`, "Section start", "Nested section body", "Leaf public detail", `id="embed-1-section"`, `id="embed-3-section"`, `href="#embed-1-subsection"`, `href="#embed-3-subsection"`} {
		if !strings.Contains(index.HTML, want) {
			t.Errorf("transclusion omitted %q: %s; target links=%+v text=%q", want, index.HTML, findNote(site, "Target.md").Links, index.Text)
		}
	}
	for _, private := range []string{"TARGET_OUTSIDE_SENTINEL", "TARGET_AFTER_SENTINEL", "PRIVATE_EMBED_LABEL_SENTINEL", "PRIVATE_EMBED_BODY_SENTINEL", "Private note.md"} {
		if strings.Contains(index.HTML+index.Text, private) {
			t.Errorf("private or out-of-section content leaked: %s", private)
		}
	}
	if !strings.Contains(index.Text, "Leaf public detail") {
		t.Fatalf("transcluded content is absent from search text %q; target text %q", index.Text, findNote(site, "Target.md").Text)
	}
	target := findNote(site, "Target.md")
	leaf := findNote(site, "Leaf.md")
	if target == nil || leaf == nil {
		t.Fatal("expected public targets")
	}
	if len(index.Links) != 2 || index.Links[0].Kind != "transclusion" || index.Links[0].Target != "Target.md" {
		t.Fatalf("transclusion relationship missing: %+v", index.Links)
	}
	if index.Links[0].Context == "" || index.Links[0].Heading != "Home" {
		t.Fatalf("transclusion backlink context missing: %+v", index.Links[0])
	}
	if len(target.Backlinks) != 3 || countLinkKind(target.Backlinks, "transclusion") != 2 {
		t.Fatalf("transclusion backlink missing: %+v", target.Backlinks)
	}
	if len(target.Links) != 4 || len(leaf.Backlinks) != 3 {
		t.Fatalf("nested public links/backlinks mismatch: target=%+v leaf=%+v", target.Links, leaf.Backlinks)
	}
	if target.Links[0].Context == "" || target.Links[0].Heading != "Section" {
		t.Fatalf("relationship excerpt or heading missing: %+v", target.Links[0])
	}
	ids := regexp.MustCompile(`\bid="([^"]+)"`).FindAllStringSubmatch(index.HTML, -1)
	seenIDs := make(map[string]bool)
	for _, match := range ids {
		if seenIDs[match[1]] {
			t.Fatalf("duplicate fragment id after transclusion: %s in %s", match[1], index.HTML)
		}
		seenIDs[match[1]] = true
	}
	if !strings.Contains(leaf.HTML, `id="detail"`) {
		t.Fatalf("block anchor missing: %s", leaf.HTML)
	}
	if !strings.Contains(target.HTML, `href="/kb/leaf/#detail"`) {
		t.Fatalf("block link did not resolve: %s", target.HTML)
	}
}

func TestUnsafeFrontmatterTagsAreRejected(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", "---\npublish: true\ntags: [safe, ../secret]\n---\nBody\n")
	if _, err := Load(Options{Vault: root}); err == nil || !strings.Contains(err.Error(), "invalid tag") {
		t.Fatalf("unsafe tag path was not rejected: %v", err)
	}
}

func TestSourceFileReplacedBySymlinkIsRejected(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "public.md", "---\npublish: true\n---\nPublic\n")
	writeVaultFile(t, root, "private.md", "---\npublish: true\n---\nPRIVATE_SYMLINK_SENTINEL\n")
	info, err := os.Stat(filepath.Join(root, "public.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "public.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "private.md"), filepath.Join(root, "public.md")); err != nil {
		t.Skipf("symlink replacement unavailable: %v", err)
	}
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFS.Close()
	result := processSourceFile(rootFS, sourceFile{rel: "public.md", info: info}, "publish", "explicit", defaultMaxFileBytes)
	if result.err == nil {
		t.Fatalf("changed source path was not rejected: %+v", result)
	}
}

func TestAssetOpenRevalidatesDiscoveredIdentity(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", "---\npublish: true\n---\n![[image.png]]\n")
	writeVaultFile(t, root, "image.png", "PUBLIC_IMAGE_BYTES")
	writeVaultFile(t, root, "private.png", "PRIVATE_IMAGE_BYTES")
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(site.Assets) != 1 {
		t.Fatalf("asset was not discovered: %+v", site.Assets)
	}
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFS.Close()
	file, err := site.Assets[0].Open(rootFS)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file)
	file.Close()
	if err != nil || string(data) != "PUBLIC_IMAGE_BYTES" {
		t.Fatalf("verified asset open failed: %q %v", data, err)
	}
	if err := os.Remove(filepath.Join(root, "image.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("private.png", filepath.Join(root, "image.png")); err != nil {
		t.Skipf("symlink replacement unavailable: %v", err)
	}
	if _, err := site.Assets[0].Open(rootFS); err == nil {
		t.Fatal("asset source replaced by a symlink was accepted")
	}
}

func TestTransclusionCycleDepthAndByteLimits(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "A.md", "---\npublish: true\n---\n![[B]]\n")
	writeVaultFile(t, root, "B.md", "---\npublish: true\n---\n![[C]]\n")
	writeVaultFile(t, root, "C.md", "---\npublish: true\n---\n![[A]]\n\nC content long enough\n")
	site, err := Load(Options{Vault: root, MaxTransclusionDepth: 8})
	if err != nil {
		t.Fatal(err)
	}
	if countDiagnostics(site, "transclusion-cycle") == 0 {
		t.Fatalf("cycle limit diagnostic missing: %+v", site.Diagnostics)
	}
	for _, note := range site.Notes {
		if strings.Contains(note.HTML, "C content long enough") && strings.Contains(note.HTML, "A.md") {
			t.Fatalf("cycle expanded recursively without bound: %s", note.HTML)
		}
	}
	depthLimited, err := Load(Options{Vault: root, MaxTransclusionDepth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if countDiagnostics(depthLimited, "transclusion-depth") == 0 {
		t.Fatalf("depth limit diagnostic missing: %+v", depthLimited.Diagnostics)
	}
	limited, err := Load(Options{Vault: root, MaxExpandedBytes: 4})
	if err != nil {
		t.Fatal(err)
	}
	if countDiagnostics(limited, "transclusion-size") == 0 {
		t.Fatalf("expanded-byte limit diagnostic missing: %+v", limited.Diagnostics)
	}
}

func TestTransclusionBoundsEscapedRenderedOutputWithoutPartialHTML(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", "---\npublish: true\n---\n![[Large]]\n")
	writeVaultFile(t, root, "Large.md", "---\npublish: true\n---\n"+strings.Repeat("&", 100)+"\n")
	site, err := Load(Options{Vault: root, MaxExpandedBytes: 200})
	if err != nil {
		t.Fatal(err)
	}
	note := findNote(site, "index.md")
	if note == nil {
		t.Fatal("index note missing")
	}
	if strings.Contains(note.HTML, `<section class="transclusion"`) || !strings.Contains(note.HTML, `class="transclusion-unavailable"`) {
		t.Fatalf("oversized rendered embed was partially published: %s", note.HTML)
	}
	if countDiagnostics(site, "transclusion-size") == 0 {
		t.Fatalf("output expansion limit was not diagnosed: %+v", site.Diagnostics)
	}
}

func TestInlineNoteEmbedFallsBackToSafeLink(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", "---\npublish: true\n---\nBefore ![[Target]] after.\n")
	writeVaultFile(t, root, "Target.md", "---\npublish: true\n---\n# Target heading\nBody\n")
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	index := findNote(site, "index.md")
	if index == nil || !strings.Contains(index.HTML, `<p>Before <a class="wikilink embed-fallback"`) || !strings.Contains(index.HTML, " after.</p>") {
		t.Fatalf("inline note embed did not fall back to an inline link: %+v", index)
	}
	if strings.Contains(index.HTML, `<section class="transclusion"`) || countDiagnostics(site, "inline-transclusion") != 1 {
		t.Fatalf("inline note embed produced invalid block markup or no diagnostic: %s %+v", index.HTML, site.Diagnostics)
	}
}

func TestObsidianHeadingIDsUseResolvedVisibleLabels(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", "---\npublish: true\n---\n# [Public visible label](Target.md)\n\n# [PRIVATE_HEADING_LABEL_SENTINEL](Private.md)\n")
	writeVaultFile(t, root, "Target.md", "---\npublish: true\n---\nTarget\n")
	writeVaultFile(t, root, "Private.md", "---\npublish: false\n---\nPrivate\n")
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	index := findNote(site, "index.md")
	if index == nil {
		t.Fatal("index note missing")
	}
	if !strings.Contains(index.HTML, `id="public-visible-label"`) {
		t.Fatalf("heading id does not match its resolved public label: %s", index.HTML)
	}
	if strings.Contains(index.HTML+index.Text, "PRIVATE_HEADING_LABEL_SENTINEL") {
		t.Fatal("private heading label leaked")
	}
	for _, heading := range index.Headings {
		if strings.Contains(heading.Text+heading.ID, "PRIVATE_HEADING_LABEL_SENTINEL") {
			t.Fatalf("private heading metadata leaked: %+v", heading)
		}
	}
}

func TestAssetPoliciesAndMediaEmbeds(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", `---
publish: true
---
![[image.png|320x180]] ![[audio.mp3]] ![[clip.mp4]] ![[paper.pdf]]
`)
	writeVaultFile(t, root, "image.png", "image")
	writeVaultFile(t, root, "audio.mp3", "audio")
	writeVaultFile(t, root, "clip.mp4", "video")
	writeVaultFile(t, root, "paper.pdf", "pdf")
	writeVaultFile(t, root, "unused.png", "unused")
	writeVaultFile(t, root, "Private/secret.png", "private")
	writeVaultFile(t, root, "active.svg", `<svg onload="ACTIVE_SVG_SENTINEL"></svg>`)
	writeVaultFile(t, root, ".obsidian/workspace.json", "OBSIDIAN_ASSET_SENTINEL")
	defaultSite, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(defaultSite.Assets) != 4 {
		t.Fatalf("referenced policy copied unexpected assets: %+v", defaultSite.Assets)
	}
	note := findNote(defaultSite, "index.md")
	for _, want := range []string{`width="320" height="180"`, `<audio`, `<video`, `class="embedded-asset" href="/assets/media/paper.pdf"`} {
		if !strings.Contains(note.HTML, want) {
			t.Errorf("media embed missing %q: %s", want, note.HTML)
		}
	}
	allowlisted, err := Load(Options{Vault: root, AssetPolicy: "allowlist", AssetAllowlist: []string{"*.png"}})
	if err != nil {
		t.Fatal(err)
	}
	if !hasAsset(allowlisted, "assets/media/unused.png") || hasAsset(allowlisted, "assets/media/Private/secret.png") || hasAsset(allowlisted, "assets/media/active.svg") {
		t.Fatalf("allowlist policy violated: %+v", allowlisted.Assets)
	}
	all, err := Load(Options{Vault: root, AssetPolicy: "all", Exclude: []string{"Private/**"}})
	if err != nil {
		t.Fatal(err)
	}
	if !hasAsset(all, "assets/media/unused.png") || hasAsset(all, "assets/media/Private/secret.png") || hasAsset(all, "assets/media/active.svg") {
		t.Fatalf("all policy bypassed excludes or safe formats: %+v", all.Assets)
	}
}

func TestAssetSearchPathsResolveBareAttachmentNames(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "note1-folder/note-1.md", "---\npublish: true\n---\n![[Paste image.png]]\n![pasted](Paste%20image.png)\n")
	writeVaultFile(t, root, "note1-folder/assets/Paste image.png", "note1-image")
	writeVaultFile(t, root, "note2-folder/note-2.md", "---\npublish: true\n---\n![[Paste image.png]]\n")
	writeVaultFile(t, root, "note2-folder/assets/Paste image.png", "note2-image")
	writeVaultFile(t, root, "assets/Paste image.png", "root-image")

	site, err := Load(Options{Vault: root, AssetSearchPaths: []string{"assets/"}})
	if err != nil {
		t.Fatal(err)
	}
	first := findNote(site, "note1-folder/note-1.md")
	second := findNote(site, "note2-folder/note-2.md")
	if first == nil || second == nil {
		t.Fatal("notes missing")
	}
	if count := strings.Count(first.HTML, "/assets/media/note1-folder/assets/Paste%20image.png"); count != 2 {
		t.Fatalf("note1 tag image references = %d, HTML: %s", count, first.HTML)
	}
	if !strings.Contains(second.HTML, "/assets/media/note2-folder/assets/Paste%20image.png") {
		t.Fatalf("note2 dynamic asset reference missing: %s", second.HTML)
	}
	if hasAsset(site, "assets/media/assets/Paste image.png") {
		t.Fatalf("root asset should not replace per-note assets: %+v", site.Assets)
	}
	for _, invalid := range [][]string{{"../assets"}, {".assets"}} {
		if _, err := Load(Options{Vault: root, AssetSearchPaths: invalid}); err == nil {
			t.Fatalf("invalid asset search path %q accepted", invalid)
		}
	}
}

func TestStaticAssetSearchPathResolvesFromVaultRoot(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "note-folder/note.md", "---\npublish: true\n---\n![[Paste image.png]]\n")
	writeVaultFile(t, root, "note-folder/assets/Paste image.png", "dynamic-image")
	writeVaultFile(t, root, "shared-assets/Paste image.png", "static-image")

	staticSite, err := Load(Options{Vault: root, StaticAssetSearchPaths: []string{"shared-assets"}})
	if err != nil {
		t.Fatal(err)
	}
	note := findNote(staticSite, "note-folder/note.md")
	if note == nil || !strings.Contains(note.HTML, "/assets/media/shared-assets/Paste%20image.png") {
		t.Fatalf("static asset reference missing: %+v", note)
	}
	if !hasAsset(staticSite, "assets/media/shared-assets/Paste image.png") {
		t.Fatalf("static asset missing: %+v", staticSite.Assets)
	}

	bothSite, err := Load(Options{Vault: root, AssetSearchPaths: []string{"assets"}, StaticAssetSearchPaths: []string{"shared-assets"}})
	if err != nil {
		t.Fatal(err)
	}
	both := findNote(bothSite, "note-folder/note.md")
	if both == nil || !strings.Contains(both.HTML, "/assets/media/note-folder/assets/Paste%20image.png") {
		t.Fatalf("note-relative asset should take precedence: %+v", both)
	}
}

func TestFrontmatterValidationAliasAmbiguityAndDeterminism(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", "---\npublish: true\n---\n[[shared]]\n")
	writeVaultFile(t, root, "A.md", "---\npublish: true\naliases: [shared]\n---\n# A\n")
	writeVaultFile(t, root, "B.md", "---\npublish: true\naliases: [shared]\n---\n# B\n")
	one, err := Load(Options{Vault: root, Concurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	four, err := Load(Options{Vault: root, Concurrency: 4})
	if err != nil {
		t.Fatal(err)
	}
	if countDiagnostics(one, "ambiguous-alias") != 2 {
		t.Fatalf("expected diagnostics for both duplicate aliases: %+v", one.Diagnostics)
	}
	for i := range one.Notes {
		if one.Notes[i].HTML != four.Notes[i].HTML || one.Notes[i].Text != four.Notes[i].Text {
			t.Fatalf("concurrent parsing changed output for %s", one.Notes[i].RelativePath)
		}
	}
	if _, err := Load(Options{Vault: writeInvalidMetadataVault(t)}); err == nil {
		t.Fatal("invalid date or unsafe slug should fail metadata validation")
	}
}

func writeInvalidMetadataVault(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", "---\npublish: true\nslug: ../escape\ncreated: whenever\n---\nBody\n")
	return root
}

func containsAll(values []string, wants ...string) bool {
	for _, want := range wants {
		found := false
		for _, value := range values {
			if value == want {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func countDiagnostics(site *Site, code string) int {
	count := 0
	for _, diagnostic := range site.Diagnostics {
		if diagnostic.Code == code {
			count++
		}
	}
	return count
}

func countLinkKind(links []Link, kind string) int {
	count := 0
	for _, link := range links {
		if link.Kind == kind {
			count++
		}
	}
	return count
}

func hasAsset(site *Site, outputPath string) bool {
	for _, asset := range site.Assets {
		if asset.OutputPath == outputPath {
			return true
		}
	}
	return false
}
