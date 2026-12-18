package content

import (
	"strings"
	"testing"
)

func TestFolderContextNotesResolveByFolderNameAndPath(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "10-areas/health/CONTEXT.md", `---
title: "Health - Context"
created: 2026-01-15
tags:
  - area/health
type: area
---

# Health

Ongoing health tracking.
`)
	writeVaultFile(t, root, "10-areas/learning/CONTEXT.md", `---
title: "Learning - Context"
created: 2026-01-15
tags:
  - area/learning
---

# Learning
`)
	writeVaultFile(t, root, "01-journal/2026/2026-02-18.md", `---
date: 2026-02-18
---

Worked on [[health]] and [[Health]], reviewed [[10-areas/learning]], and opened [[10-areas/learning/CONTEXT]].
`)
	site, err := Load(Options{Vault: root, Mode: "implicit", Include: []string{"**/*.md"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(site.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", site.Diagnostics)
	}
	journal := findNote(site, "01-journal/2026/2026-02-18.md")
	if journal == nil {
		t.Fatal("journal note missing")
	}
	if journal.Created != "2026-02-18" || journal.CreatedAt != "" {
		t.Fatalf("journal date metadata = %q / %q, want 2026-02-18 date", journal.Created, journal.CreatedAt)
	}
	for _, want := range []string{
		`href="/10-areas/health/context/"`,
		`href="/10-areas/learning/context/"`,
	} {
		if !strings.Contains(journal.HTML, want) {
			t.Errorf("journal HTML missing resolved folder link %s: %s", want, journal.HTML)
		}
	}
	if strings.Contains(journal.HTML, "Unavailable note") {
		t.Fatalf("folder context links did not resolve: %s", journal.HTML)
	}
	if len(journal.Links) != 4 {
		t.Fatalf("journal relationships = %+v, want 4", journal.Links)
	}
	health := findNote(site, "10-areas/health/CONTEXT.md")
	if health == nil {
		t.Fatal("health context note missing")
	}
	if len(health.Tags) != 1 || health.Tags[0] != "area/health" {
		t.Fatalf("context tags = %v, want [area/health]", health.Tags)
	}
	if health.Title != "Health - Context" {
		t.Fatalf("context title = %q", health.Title)
	}
}

func TestFolderContextNameIsUniqueAndPublishedOnly(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "a/health/CONTEXT.md", "---\npublish: true\n---\nA health")
	writeVaultFile(t, root, "b/health/CONTEXT.md", "---\npublish: true\n---\nB health")
	writeVaultFile(t, root, "private/secret/CONTEXT.md", "---\npublish: false\ntitle: Secret Context\n---\nSecret context body")
	writeVaultFile(t, root, "index.md", "---\npublish: true\n---\n[[health]] and [[secret]] and [[a/health]] and [[b/health]]\n")
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	index := findNote(site, "index.md")
	if index == nil {
		t.Fatal("index note missing")
	}
	if strings.Contains(index.HTML, "Secret Context") || strings.Contains(index.HTML, "Secret context body") {
		t.Fatalf("private folder context leaked into output: %s", index.HTML)
	}
	if !strings.Contains(index.HTML, `href="/a/health/context/"`) || !strings.Contains(index.HTML, `href="/b/health/context/"`) {
		t.Fatalf("qualified folder context paths did not resolve: %s", index.HTML)
	}
	unavailable := strings.Count(index.HTML, "Unavailable note")
	if unavailable != 2 {
		t.Fatalf("ambiguous and private folder links rendered %d unavailable notes, want 2: %s", unavailable, index.HTML)
	}
	if len(index.Links) != 2 {
		t.Fatalf("resolved relationships = %+v, want the two qualified folder links", index.Links)
	}
	diagnostics := 0
	for _, d := range site.Diagnostics {
		if d.Code == "unresolved-reference" {
			diagnostics++
			if strings.Contains(d.Message, "Secret") || strings.Contains(d.Message, "secret") {
				t.Fatalf("diagnostic leaked private folder metadata: %+v", d)
			}
		}
	}
	if diagnostics != 2 {
		t.Fatalf("unresolved-reference diagnostics = %d, want 2: %+v", diagnostics, site.Diagnostics)
	}
}

func TestExplicitNotePathWinsOverFolderContextAlias(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "health.md", "---\npublish: true\ntitle: Health note\n---\nStandalone health note.")
	writeVaultFile(t, root, "health/CONTEXT.md", "---\npublish: true\ntitle: Health context\n---\nFolder context.")
	writeVaultFile(t, root, "index.md", "---\npublish: true\n---\n[[health]]")
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	index := findNote(site, "index.md")
	if index == nil {
		t.Fatal("index note missing")
	}
	if len(site.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", site.Diagnostics)
	}
	if !strings.Contains(index.HTML, `href="/health/"`) || len(index.Links) != 1 || index.Links[0].Target != "health.md" {
		t.Fatalf("link did not prefer the explicit note path: %s / %+v", index.HTML, index.Links)
	}
}

func TestDateFrontmatterFallbackAndCreatedPrecedence(t *testing.T) {
	root := t.TempDir()
	writeVaultFile(t, root, "dated.md", "---\npublish: true\ndate: 2026-02-18\n---\nDated.")
	writeVaultFile(t, root, "both.md", "---\npublish: true\ncreated: 2026-01-02\ndate: 2026-02-18\n---\nBoth.")
	site, err := Load(Options{Vault: root})
	if err != nil {
		t.Fatal(err)
	}
	if dated := findNote(site, "dated.md"); dated == nil || dated.Created != "2026-02-18" {
		t.Fatalf("date fallback not applied: %+v", dated)
	}
	if both := findNote(site, "both.md"); both == nil || both.Created != "2026-01-02" {
		t.Fatalf("created did not take precedence over date: %+v", both)
	}

	invalid := t.TempDir()
	writeVaultFile(t, invalid, "bad.md", "---\npublish: true\ndate: not-a-date\n---\nBad.")
	if _, err := Load(Options{Vault: invalid}); err == nil || !strings.Contains(err.Error(), `"date"`) {
		t.Fatalf("expected invalid date frontmatter error, got %v", err)
	}
}
