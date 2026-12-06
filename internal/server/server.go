// Package server provides a development-only static preview and live reload.
package server

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aancw/vaw/internal/builder"
	"github.com/aancw/vaw/internal/config"
	"github.com/fsnotify/fsnotify"
)

type Options struct {
	ConfigPath string
	Config     config.Config
	Reload     func() (config.Config, error)
	NoOpen     bool
	Log        io.Writer
}

// Handler injects reload support into preview responses only, never static output.
func Handler(dir, escapedBase string, revision *atomic.Uint64, live bool) http.Handler {
	base, _ := url.PathUnescape(escapedBase)
	prefix := strings.TrimSuffix(base, "/")
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != prefix && !strings.HasPrefix(r.URL.Path, prefix+"/") {
			http.NotFound(w, r)
			return
		}
		local := strings.TrimPrefix(r.URL.Path, prefix)
		if local == "/__vaw_events" && live {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			f, ok := w.(http.Flusher)
			if !ok {
				return
			}
			old := revision.Load()
			fmt.Fprintf(w, "data: %d\n\n", old)
			f.Flush()
			tick := time.NewTicker(250 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-r.Context().Done():
					return
				case <-tick.C:
					if n := revision.Load(); n != old {
						fmt.Fprintf(w, "data: %d\n\n", n)
						f.Flush()
						old = n
					}
				}
			}
		}
		if local == "/__vaw_reload.js" && live {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			io.WriteString(w, `(()=>{let v;const s=document.currentScript;const e=new EventSource(s.src.replace('__vaw_reload.js','__vaw_events'));e.onmessage=x=>{if(v!==undefined&&v!==x.data)location.reload();v=x.data}})();`)
			return
		}
		clone := r.Clone(r.Context())
		u := *r.URL
		u.Path = local
		if u.Path == "" {
			u.Path = "/"
		}
		u.RawPath = ""
		clone.URL = &u
		if !live || r.Method != "GET" || (filepath.Ext(local) != "" && !strings.HasSuffix(local, ".html")) {
			files.ServeHTTP(w, clone)
			return
		}
		capture := &response{header: make(http.Header)}
		files.ServeHTTP(capture, clone)
		if capture.status == http.StatusNotFound {
			if page, e := os.ReadFile(filepath.Join(dir, "404.html")); e == nil {
				capture.body = page
				capture.header.Set("Content-Type", "text/html; charset=utf-8")
				capture.header.Del("Content-Length")
			}
		}
		for k, v := range capture.header {
			for _, s := range v {
				w.Header().Add(k, s)
			}
		}
		body := capture.body
		if strings.Contains(capture.header.Get("Content-Type"), "text/html") {
			script := []byte(`<script src="` + strings.TrimRight(escapedBase, "/") + `/__vaw_reload.js" defer></script>`)
			body = []byte(strings.Replace(string(body), "</body>", string(script)+"</body>", 1))
			w.Header().Del("Content-Length")
		}
		w.Header().Set("Cache-Control", "no-store")
		status := capture.status
		if status == 0 {
			status = 200
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	})
}

type response struct {
	header http.Header
	body   []byte
	status int
}

func (r *response) Header() http.Header { return r.header }
func (r *response) WriteHeader(s int) {
	if r.status == 0 {
		r.status = s
	}
}
func (r *response) Write(b []byte) (int, error) { r.body = append(r.body, b...); return len(b), nil }

func Serve(ctx context.Context, o Options) error {
	if o.Log == nil {
		o.Log = io.Discard
	}
	c := o.Config
	configPath, e := filepath.Abs(o.ConfigPath)
	if e != nil {
		return e
	}
	o.ConfigPath = configPath
	addr := net.JoinHostPort(c.Server.Host, fmt.Sprint(c.Server.Port))
	ln, e := net.Listen("tcp", addr)
	if e != nil {
		return e
	}
	if c.Server.Port == 0 {
		c.Server.Port = ln.Addr().(*net.TCPAddr).Port
	}
	var revision atomic.Uint64
	var mu sync.RWMutex
	handler := Handler(c.Output.Directory, c.BasePath(), &revision, c.Server.LiveReload)
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.RLock()
		h := handler
		mu.RUnlock()
		h.ServeHTTP(w, r)
	})}
	watcher, e := fsnotify.NewWatcher()
	if e != nil {
		ln.Close()
		return e
	}
	defer watcher.Close()
	roots := func(c config.Config) []string {
		r := []string{c.Content.Directory, filepath.Dir(o.ConfigPath)}
		if c.Theme.Directory != "" {
			r = append(r, c.Theme.Directory)
		}
		if c.Theme.CustomCSS != "" {
			r = append(r, filepath.Dir(c.Theme.CustomCSS))
		}
		if c.Site.Favicon != "" && !strings.HasPrefix(c.Site.Favicon, "https://") && !strings.HasPrefix(c.Site.Favicon, "http://") {
			r = append(r, filepath.Dir(c.Site.Favicon))
		}
		return r
	}
	add := func(root string) {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
			if e != nil {
				return nil
			}
			if d.IsDir() {
				if p != root && (strings.HasPrefix(d.Name(), ".") || isWithin(c.Output.Directory, p) || isWithin(c.Build.CacheDirectory, p)) {
					return filepath.SkipDir
				}
				_ = watcher.Add(p)
			}
			return nil
		})
	}
	for _, r := range roots(c) {
		add(r)
	}
	url := "http://" + ln.Addr().String() + c.BasePath()
	fmt.Fprintln(o.Log, "Preview:", url)
	if !o.NoOpen {
		if e = openBrowser(url); e != nil {
			fmt.Fprintln(o.Log, "Open preview manually:", e)
		}
	}
	errors := make(chan error, 1)
	go func() { errors <- srv.Serve(ln) }()
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
		_ = srv.Close()
	}()
	var pending <-chan time.Time
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-errors:
			if e == http.ErrServerClosed {
				return nil
			}
			return e
		case e, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			fmt.Fprintln(o.Log, "Watch:", e)
		case event, ok := <-watcher.Events:
			if !ok {
				return nil
			}
			if event.Op == fsnotify.Chmod {
				continue
			}
			if isWithin(c.Output.Directory, event.Name) || isWithin(c.Build.CacheDirectory, event.Name) {
				continue
			}
			name := filepath.Base(event.Name)
			explicit := false
			eventAbs, _ := filepath.Abs(event.Name)
			for _, p := range []string{o.ConfigPath, c.Theme.CustomCSS, c.Site.Favicon} {
				if p == "" {
					continue
				}
				abs, _ := filepath.Abs(p)
				if abs == eventAbs {
					explicit = true
				}
			}
			if strings.HasPrefix(name, ".") && !explicit {
				continue
			}
			if event.Op&fsnotify.Create != 0 {
				if info, e := os.Lstat(event.Name); e == nil && info.IsDir() {
					add(event.Name)
				}
			}
			if timer != nil {
				timer.Stop()
			}
			timer = time.NewTimer(150 * time.Millisecond)
			pending = timer.C
		case <-pending:
			pending = nil
			next := c
			var e error
			if o.Reload != nil {
				next, e = o.Reload()
			}
			if next.Server.Host != c.Server.Host || next.Server.Port != c.Server.Port {
				fmt.Fprintln(o.Log, "Server address changed; restart preview to use the new host/port.")
				next.Server.Host = c.Server.Host
				next.Server.Port = c.Server.Port
			}
			var result *builder.Result
			if e == nil {
				result, e = builder.Build(next)
			}
			if e != nil {
				fmt.Fprintln(o.Log, "Rebuild failed (previous output preserved):", e)
				if result != nil {
					for _, d := range result.Site.Diagnostics {
						fmt.Fprintf(o.Log, "%s: %s: %s\n", d.Path, d.Code, d.Message)
					}
				}
				continue
			}
			c = next
			mu.Lock()
			handler = Handler(c.Output.Directory, c.BasePath(), &revision, c.Server.LiveReload)
			mu.Unlock()
			revision.Add(1)
			for _, r := range roots(c) {
				add(r)
			}
			fmt.Fprintln(o.Log, "Rebuilt", c.Output.Directory)
		}
	}
}
func isWithin(parent, child string) bool {
	a, e := filepath.Abs(parent)
	if e != nil {
		return false
	}
	b, e := filepath.Abs(child)
	if e != nil {
		return false
	}
	r, e := filepath.Rel(a, b)
	return e == nil && (r == "." || (!strings.HasPrefix(r, ".."+string(filepath.Separator)) && r != ".."))
}
func openBrowser(target string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", target)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		c = exec.Command("xdg-open", target)
	}
	return c.Start()
}
