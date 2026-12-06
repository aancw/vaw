package server

import (
	"context"
	"github.com/aancw/vaw/internal/builder"
	"github.com/aancw/vaw/internal/config"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPreviewInjectionNeverChangesStaticFiles(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "index.html")
	original := "<html><body>Published content</body></html>"
	if e := os.WriteFile(p, []byte(original), 0600); e != nil {
		t.Fatal(e)
	}
	var rev atomic.Uint64
	h := Handler(d, "/my%20notes/", &rev, true)
	for _, path := range []string{"/my%20notes/", "/my%20notes/__vaw_reload.js"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://example.test"+path, nil))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		if path == "/my%20notes/" && !strings.Contains(w.Body.String(), "/__vaw_reload.js") {
			t.Fatal("reload script missing")
		}
	}
	data, e := os.ReadFile(p)
	if e != nil || string(data) != original {
		t.Fatal("preview modified static output")
	}
	w := httptest.NewRecorder()
	Handler(d, "/", &rev, false).ServeHTTP(w, httptest.NewRequest("GET", "http://example.test/", nil))
	if strings.Contains(w.Body.String(), "__vaw") {
		t.Fatal("reload enabled when disabled")
	}
}

type channelLog struct{ lines chan string }

func (l channelLog) Write(p []byte) (int, error) {
	select {
	case l.lines <- string(p):
	default:
	}
	return len(p), nil
}
func TestWatchRebuildAndFailedBuildPreserveOutput(t *testing.T) {
	d, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	c := config.Defaults()
	c.Content.Directory = filepath.Join(d, "content")
	c.Output.Directory = filepath.Join(d, "dist")
	c.Build.Incremental = false
	c.Server.Port = 0
	iconRoot, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	c.Site.Favicon = filepath.Join(iconRoot, "icon.png")
	if e = os.WriteFile(c.Site.Favicon, []byte("OLD-FAVICON"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.MkdirAll(c.Content.Directory, 0755); e != nil {
		t.Fatal(e)
	}
	source := filepath.Join(c.Content.Directory, "index.md")
	write := func(body string) {
		t.Helper()
		if e := os.WriteFile(source, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("---\npublish: true\n---\n# Before\n")
	buildConfig := c
	buildConfig.Server.Port = 8080
	if _, e = builder.Build(buildConfig); e != nil {
		t.Fatal(e)
	}
	logs := make(chan string, 100)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, Options{Config: c, ConfigPath: filepath.Join(d, "vaw.yaml"), NoOpen: true, Log: channelLog{logs}})
	}()
	var address string
	for address == "" {
		select {
		case line := <-logs:
			if strings.HasPrefix(line, "Preview: ") {
				address = strings.TrimSpace(strings.TrimPrefix(line, "Preview: "))
			}
		case e := <-done:
			t.Fatalf("server stopped: %v", e)
		case <-ctx.Done():
			t.Fatal("preview did not start")
		}
	}
	fetch := func() string {
		r, e := http.Get(address)
		if e != nil {
			return ""
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	if !strings.Contains(fetch(), "Before") {
		t.Fatal("initial output missing")
	}
	// Serve validates source with a real configured port on subsequent builds.
	write("---\npublish: true\n---\n# After\n")
	rebuilt := 0
	for {
		select {
		case line := <-logs:
			if strings.Contains(line, "Rebuilt") {
				if !strings.Contains(fetch(), "After") {
					t.Fatal("rebuilt output missing")
				}
				if rebuilt == 0 {
					rebuilt = 1
					if e = os.WriteFile(c.Site.Favicon, []byte("NEW-FAVICON"), 0600); e != nil {
						t.Fatal(e)
					}
				} else if rebuilt == 1 {
					rebuilt = 2
					matches, _ := filepath.Glob(filepath.Join(c.Output.Directory, "assets", "favicon-*"))
					found := false
					for _, p := range matches {
						b, _ := os.ReadFile(p)
						if string(b) == "NEW-FAVICON" {
							found = true
						}
					}
					if !found {
						t.Fatal("external favicon was not rebuilt")
					}
					write("---\npublish: [invalid]\n---\n# Broken\n")
				}
			}
			if strings.Contains(line, "Rebuild failed") {
				if rebuilt < 2 {
					t.Fatal(line)
				}
				if !strings.Contains(fetch(), "After") {
					t.Fatal("failed rebuild changed output")
				}
				cancel()
				if e := <-done; e != nil {
					t.Fatal(e)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("watch did not rebuild")
		}
	}
}
