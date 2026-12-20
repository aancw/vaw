package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPrecedenceAndValidation(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "vaw.yaml")
	if e := os.WriteFile(p, []byte("site:\n  title: Research\ncontent:\n  directory: notes\n"), 0600); e != nil {
		t.Fatal(e)
	}
	c, e := Load(p, true)
	if e != nil {
		t.Fatal(e)
	}
	if c.Content.Directory != filepath.Join(d, "notes") || c.Publishing.Mode != "explicit" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	t.Setenv("VAW_VAULT", "override")
	t.Setenv("VAW_SITE_TITLE", "vaw Wiki")
	c, e = Load(p, true)
	if e != nil || c.Content.Directory != "override" || c.Site.Title != "vaw Wiki" {
		t.Fatalf("override: %+v %v", c, e)
	}
	for _, s := range []string{"unknown: true\n", "publishing:\n  mode: typo\n", "site:\n  base_url: javascript:alert(1)\n", "---\nsite:\n title: one\n---\nsite:\n title: two\n"} {
		if e = os.WriteFile(p, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
		if _, e = Load(p, true); e == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}
func TestBasePath(t *testing.T) {
	c := Defaults()
	c.Site.BaseURL = "https://example.com/knowledge"
	if c.BasePath() != "/knowledge/" {
		t.Fatal(c.BasePath())
	}
}

func TestTypographyPresetValidation(t *testing.T) {
	c := Defaults()
	for _, preset := range []string{"editorial", "technical", "minimal"} {
		c.Theme.Typography = preset
		if err := c.Validate(); err != nil {
			t.Fatalf("preset %q: %v", preset, err)
		}
	}
	c.Theme.Typography = "unsupported"
	if err := c.Validate(); err == nil {
		t.Fatal("accepted unsupported typography preset")
	}
}

func TestAssetSearchPathValidation(t *testing.T) {
	c := Defaults()
	if !c.Assets.Dynamic || c.Assets.Static {
		t.Fatalf("asset search defaults = dynamic:%v static:%v", c.Assets.Dynamic, c.Assets.Static)
	}
	for _, path := range []string{"assets", "notes/attachments/"} {
		c.Assets.SearchPaths = []string{path}
		if err := c.Validate(); err != nil {
			t.Fatalf("valid search path %q rejected: %v", path, err)
		}
	}
	for _, path := range []string{"", ".", "..", "../assets", "/assets", "assets/../secret", ".hidden", "C:/assets"} {
		c.Assets.SearchPaths = []string{path}
		if err := c.Validate(); err == nil {
			t.Fatalf("invalid search path %q accepted", path)
		}
	}
	c.Assets.SearchPaths = nil
	c.Assets.StaticPaths = []string{"shared-assets"}
	if err := c.Validate(); err != nil {
		t.Fatalf("valid static path rejected: %v", err)
	}
	c.Assets.StaticPaths = []string{"../shared-assets"}
	if err := c.Validate(); err == nil {
		t.Fatal("invalid static path accepted")
	}
}
