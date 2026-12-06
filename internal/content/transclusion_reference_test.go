package content

import (
	"regexp"
	"strings"
	"testing"
)

func TestTransclusionFootnotesAndOutOfSectionFragments(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "index.md", `---
publish: true
---
# Home

Host reference[^host].

![[Target]]

![[Target]]

![[Target#Section]]

[^host]: Host footnote.
`)
	writeVaultFile(t, root, "Target.md", `---
publish: true
---
# Section

Target reference[^shared] and [outside](#outside).

# Next

Outside the selected section.

# Outside

Outside heading.

[^shared]: Target footnote.
`)

	site, err := Load(Options{Vault: root, BasePath: "/kb/"})
	if err != nil {
		t.Fatal(err)
	}
	home := findNote(site, "index.md")
	if home == nil {
		t.Fatal("home note missing")
	}

	idPattern := regexp.MustCompile(`\bid="([^"]+)"`)
	hrefPattern := regexp.MustCompile(`\bhref="#([^"]+)"`)
	ids := make(map[string]bool)
	for _, match := range idPattern.FindAllStringSubmatch(home.HTML, -1) {
		if ids[match[1]] {
			t.Errorf("duplicate id %q in rendered page", match[1])
		}
		ids[match[1]] = true
	}
	for _, match := range hrefPattern.FindAllStringSubmatch(home.HTML, -1) {
		if !ids[match[1]] {
			t.Errorf("local reference #%s has no matching id", match[1])
		}
	}
	for _, want := range []string{
		`id="fn:1"`,
		`id="embed-1-fn:1"`,
		`id="embed-2-fn:1"`,
		`href="/kb/target/#fn:1"`,
		`href="/kb/target/#outside"`,
	} {
		if !strings.Contains(home.HTML, want) {
			t.Errorf("rendered page is missing %q: %s", want, home.HTML)
		}
	}
	if strings.Contains(home.HTML, `href="#embed-3-fn:1"`) {
		t.Errorf("section embed linked to a footnote definition outside its selection: %s", home.HTML)
	}
}
