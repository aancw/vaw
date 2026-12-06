package cli

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestInitDoesNotOverwrite(t *testing.T) {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cmd := New("dev")
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetArgs([]string{"init", d})
	if e := cmd.Execute(); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(d, "content", "index.md")
	before, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	cmd = New("dev")
	cmd.SetArgs([]string{"init", d})
	if e = cmd.Execute(); e == nil {
		t.Fatal("overwrote config")
	}
	after, e := os.ReadFile(p)
	if e != nil || string(before) != string(after) {
		t.Fatal("changed source note")
	}
}

func TestBareCommandBuildsFromDefaultConfig(t *testing.T) {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content := filepath.Join(d, "content")
	if err := os.Mkdir(content, 0755); err != nil {
		t.Fatal(err)
	}
	config := "site:\n  title: Wiki title\ncontent:\n  directory: content\noutput:\n  directory: dist\n"
	if err := os.WriteFile(filepath.Join(d, "vaw.yaml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	note := "---\npublish: true\n---\n# Home\n"
	if err := os.WriteFile(filepath.Join(content, "index.md"), []byte(note), 0600); err != nil {
		t.Fatal(err)
	}
	oldwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldwd) })

	cmd := New("dev")
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(d, "dist", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(page, []byte("Wiki title")) {
		t.Fatal("bare command did not use site settings from vaw.yaml")
	}
}

func TestInitRejectsSymlinkDestinations(t *testing.T) {
	for _, kind := range []string{"ignore", "content"} {
		t.Run(kind, func(t *testing.T) {
			d := t.TempDir()
			external := t.TempDir()
			sentinel := filepath.Join(external, "private.md")
			if e := os.WriteFile(sentinel, []byte("PRIVATE-SENTINEL"), 0600); e != nil {
				t.Fatal(e)
			}
			if kind == "ignore" {
				if e := os.Symlink(sentinel, filepath.Join(d, ".gitignore")); e != nil {
					t.Skip(e)
				}
			} else {
				if e := os.Symlink(external, filepath.Join(d, "content")); e != nil {
					t.Skip(e)
				}
			}
			cmd := New("dev")
			cmd.SetArgs([]string{"init", d})
			if e := cmd.Execute(); e == nil {
				t.Fatal("accepted symlink")
			}
			b, e := os.ReadFile(sentinel)
			if e != nil || string(b) != "PRIVATE-SENTINEL" {
				t.Fatal("modified source")
			}
			if _, e = os.Stat(filepath.Join(external, "index.md")); !os.IsNotExist(e) {
				t.Fatal("created source note")
			}
		})
	}
}
func TestFlagOverridesInvalidEnvironment(t *testing.T) {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if e := os.WriteFile(filepath.Join(d, "index.md"), []byte("---\npublish: true\n---\n# Note\n"), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("VAW_BASE_URL", "javascript:bad")
	cmd := New("dev")
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetArgs([]string{"check", "--vault", d, "--base-url", "https://example.com/"})
	if e := cmd.Execute(); e != nil {
		t.Fatal(e)
	}
}
func TestPreviewEncodedBasePath(t *testing.T) {
	d := t.TempDir()
	if e := os.WriteFile(filepath.Join(d, "index.html"), []byte("ok"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, base := range []string{"/my%20notes/", "/%E7%AC%94%E8%AE%B0/"} {
		h := previewHandler(d, base)
		r := httptest.NewRequest("GET", "http://example.test"+base, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != "ok" {
			t.Fatalf("%s: %d %s", base, w.Code, w.Body.String())
		}
	}
}

func TestInitPreflightsAllDestinationsBeforeWriting(t *testing.T) {
	d, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"build.sh", ".gitignore"} {
		if e = os.WriteFile(filepath.Join(d, p), []byte("KEEP-EXISTING-BYTES"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	cmd := New("dev")
	cmd.SetArgs([]string{"init", d})
	if e = cmd.Execute(); e == nil {
		t.Fatal("initialization accepted conflicting build script")
	}
	for _, p := range []string{"build.sh", ".gitignore"} {
		b, e := os.ReadFile(filepath.Join(d, p))
		if e != nil || string(b) != "KEEP-EXISTING-BYTES" {
			t.Fatalf("changed %s", p)
		}
	}
	for _, p := range []string{"vaw.yaml", "content"} {
		if _, e = os.Stat(filepath.Join(d, p)); !os.IsNotExist(e) {
			t.Fatalf("created %s on failed initialization", p)
		}
	}
}
