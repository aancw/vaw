package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/aancw/vaw/internal/builder"
	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/content"
	"github.com/aancw/vaw/internal/server"
	"github.com/spf13/cobra"
)

func Execute(version string) error { return New(version).Execute() }
func New(version string) *cobra.Command {
	var filename string
	var jsonOutput bool
	root := &cobra.Command{Use: "vaw", Short: "Publish an Obsidian vault as a static website", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().StringVar(&filename, "config", "vaw.yaml", "Configuration file")
	root.PersistentFlags().BoolVar(&jsonOutput, "json", false, "Emit machine-readable output")
	load := func() (config.Config, error) { return config.Read(filename, root.PersistentFlags().Changed("config")) }
	var defaultRun func(*cobra.Command, []string) error
	for _, name := range []string{"build", "check", "inspect", "stats", "serve"} {
		name := name
		var vault, output, baseURL, host string
		var strict, clean, verbose, noOpen bool
		var port int
		cmd := &cobra.Command{Use: name, Short: map[string]string{"build": "Generate a complete static website", "check": "Validate public notes and references", "inspect": "List public notes and publication counts", "stats": "Show publication statistics", "serve": "Preview locally with watched rebuilds and live reload"}[name]}
		cmd.Flags().StringVar(&vault, "vault", "", "Override content directory")
		cmd.Flags().StringVar(&output, "output", "", "Override output directory")
		cmd.Flags().StringVar(&baseURL, "base-url", "", "Override site base URL")
		cmd.Flags().BoolVar(&strict, "strict", false, "Fail on any diagnostic")
		cmd.Flags().BoolVar(&verbose, "verbose", false, "Show diagnostics")
		if name == "build" {
			cmd.Flags().BoolVar(&clean, "clean", false, "Replace all generator-owned output (always enabled)")
		}
		if name == "serve" {
			cmd.Flags().StringVar(&host, "host", "", "Preview bind address (default 127.0.0.1)")
			cmd.Flags().IntVar(&port, "port", 0, "Preview port")
			cmd.Flags().BoolVar(&noOpen, "no-open", false, "Do not open a browser")
		}
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("%s takes no positional arguments", name)
			}
			c, e := load()
			if e != nil {
				return e
			}
			if cmd.Flags().Changed("vault") {
				c.Content.Directory = vault
			}
			if cmd.Flags().Changed("output") {
				c.Output.Directory = output
			}
			if cmd.Flags().Changed("base-url") {
				c.Site.BaseURL = baseURL
			}
			if cmd.Flags().Changed("strict") {
				c.Publishing.Strict = strict
			}
			if host != "" {
				c.Server.Host = host
			}
			if cmd.Flags().Changed("port") {
				c.Server.Port = port
			}
			if e = c.Validate(); e != nil {
				return e
			}
			var site *content.Site
			var result *builder.Result
			if name == "build" || name == "serve" {
				result, e = builder.Build(c)
				if result != nil {
					site = result.Site
				}
			} else {
				site, e = builder.Analyze(c)
			}
			if e != nil {
				if site != nil && !jsonOutput {
					printDiagnostics(cmd, site)
				}
				return e
			}
			summary := map[string]any{"discovered": site.Discovered, "published": len(site.Notes), "excluded": site.Excluded, "attachments": len(site.Assets), "diagnostics": site.Diagnostics}
			links := 0
			orphans := 0
			tags := map[string]bool{}
			edges := map[string]bool{}
			for _, n := range site.Notes {
				links += len(n.Links)
				connected := false
				for _, l := range n.Links {
					if l.Target != n.RelativePath {
						edges[n.RelativePath+"\x00"+l.Target] = true
					}
					if l.Target != n.RelativePath {
						connected = true
					}
				}
				for _, l := range n.Backlinks {
					if l.Target != n.RelativePath {
						connected = true
					}
				}
				for _, tag := range n.Tags {
					tags[tag] = true
				}
				if !connected {
					orphans++
				}
			}
			summary["internal_links"] = links
			summary["orphan_notes"] = orphans
			summary["tags"] = len(tags)
			summary["graph_nodes"] = len(site.Notes)
			summary["graph_edges"] = len(edges)
			files, pages, bytes := outputMetrics(c.Output.Directory)
			summary["generated_files"] = files
			summary["generated_pages"] = pages
			summary["graph_enabled"] = c.Graph.Enabled
			summary["graph_visible_limit"] = c.Graph.MaxNodes
			summary["output_bytes"] = bytes
			if name == "inspect" {
				notes := []map[string]string{}
				for _, n := range site.Notes {
					notes = append(notes, map[string]string{"path": n.RelativePath, "title": n.Title, "url": n.URL})
				}
				summary["notes"] = notes
			}
			if result != nil {
				summary["duration_ms"] = result.Duration.Milliseconds()
				summary["output"] = result.Output
				summary["cache_hit"] = result.CacheHit
			}
			if jsonOutput {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				if e = enc.Encode(summary); e != nil {
					return e
				}
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "%d public notes, %d excluded, %d referenced assets, %d diagnostics\n", len(site.Notes), site.Excluded, len(site.Assets), len(site.Diagnostics))
				if name == "inspect" {
					for _, n := range site.Notes {
						fmt.Fprintf(cmd.OutOrStdout(), "  %s  %s\n", n.URL, n.Title)
					}
				}
				if verbose || name == "check" {
					printDiagnostics(cmd, site)
				}
				if result != nil {
					fmt.Fprintf(cmd.OutOrStdout(), "Built %s in %s\n", result.Output, result.Duration.Round(1e6))
				}
			}
			if name == "check" && len(site.Diagnostics) > 0 {
				return fmt.Errorf("validation found %d diagnostic(s)", len(site.Diagnostics))
			}
			if name == "serve" {
				ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
				defer cancel()
				reload := func() (config.Config, error) {
					next, e := load()
					if e != nil {
						return next, e
					}
					if cmd.Flags().Changed("vault") {
						next.Content.Directory = vault
					}
					if cmd.Flags().Changed("output") {
						next.Output.Directory = output
					}
					if cmd.Flags().Changed("base-url") {
						next.Site.BaseURL = baseURL
					}
					if cmd.Flags().Changed("strict") {
						next.Publishing.Strict = strict
					}
					if host != "" {
						next.Server.Host = host
					}
					if cmd.Flags().Changed("port") {
						next.Server.Port = port
					}
					return next, next.Validate()
				}
				return server.Serve(ctx, server.Options{ConfigPath: filename, Config: c, Reload: reload, NoOpen: noOpen, Log: cmd.ErrOrStderr()})
			}
			return nil
		}
		if name == "build" {
			defaultRun = cmd.RunE
		}
		root.AddCommand(cmd)
	}
	root.RunE = defaultRun
	root.AddCommand(&cobra.Command{Use: "version", Short: "Print installed generator version", Args: cobra.NoArgs, Run: func(cmd *cobra.Command, args []string) {
		if jsonOutput {
			_ = json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]string{"name": "vaw", "version": version})
		} else {
			fmt.Fprintln(cmd.OutOrStdout(), "vaw", version)
		}
	}})
	cfgCmd := &cobra.Command{Use: "config", Short: "Configuration tools"}
	cfgCmd.AddCommand(&cobra.Command{Use: "validate", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		c, e := load()
		if e == nil {
			e = c.Validate()
		}
		if e == nil {
			fmt.Fprintln(cmd.OutOrStdout(), "Configuration valid")
		}
		return e
	}})
	root.AddCommand(cfgCmd)
	projectCommands(root, load, &filename, &jsonOutput, version)
	var external, deployment string
	initCmd := &cobra.Command{Use: "init [directory]", Short: "Initialize a safe, explicit-publishing project", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		dir := "."
		if len(args) > 0 {
			dir = args[0]
		}
		provider := deployment
		if provider == "cloudflare" {
			provider = "cloudflare-pages"
		}
		if provider != "" && provider != "cloudflare-pages" && provider != "cloudflare-workers" && provider != "github-pages" && provider != "static" {
			return fmt.Errorf("unsupported deployment %q", deployment)
		}
		return initialize(dir, external, version, provider, cmd)
	}}
	initCmd.Flags().StringVar(&external, "vault", "", "Use an existing vault without changing its notes")
	initCmd.Flags().StringVar(&deployment, "deployment", "", "Deployment target: cloudflare, cloudflare-workers, github-pages or static")
	root.AddCommand(initCmd)
	return root
}

func previewHandler(dir, escapedBase string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	base, _ := url.PathUnescape(escapedBase)
	if base == "/" {
		return files
	}
	prefix := strings.TrimSuffix(base, "/")
	strip := http.StripPrefix(prefix, files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != prefix && !strings.HasPrefix(r.URL.Path, prefix+"/") {
			http.NotFound(w, r)
			return
		}
		copy := r.Clone(r.Context())
		u := *r.URL
		u.RawPath = ""
		copy.URL = &u
		strip.ServeHTTP(w, copy)
	})
}
func printDiagnostics(cmd *cobra.Command, s *content.Site) {
	for _, d := range s.Diagnostics {
		fmt.Fprintf(cmd.ErrOrStderr(), "%s: %s: %s\n", d.Path, d.Code, d.Message)
	}
}
func initialize(dir, vault, version, deployment string, cmd *cobra.Command) error {
	if _, e := projectFiles(dir, deployment); e != nil {
		return e
	}
	// Preflight every initialization destination before making any changes.
	for _, p := range []string{dir, filepath.Join(dir, "vaw.yaml"), filepath.Join(dir, ".gitignore")} {
		if err := rejectSymlinkPath(p); err != nil {
			return err
		}
	}
	if vault == "" {
		if err := rejectSymlinkPath(filepath.Join(dir, "content", "index.md")); err != nil {
			return err
		}
	}
	if info, err := os.Lstat(filepath.Join(dir, ".gitignore")); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf(".gitignore must be a regular file")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	target := filepath.Join(dir, "vaw.yaml")
	if _, err := os.Lstat(target); err == nil {
		return fmt.Errorf("%s already exists; initialization will not overwrite it", target)
	} else if !os.IsNotExist(err) {
		return err
	}
	c := config.Defaults()
	if vault != "" {
		abs, e := filepath.Abs(vault)
		if e != nil {
			return e
		}
		info, e := os.Stat(abs)
		if e != nil {
			return e
		}
		if !info.IsDir() {
			return fmt.Errorf("vault must be a directory")
		}
		c.Content.Directory = abs
		projectAbs, e := filepath.Abs(dir)
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(abs, filepath.Join(projectAbs, "dist"))
		if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			c.Output.Directory = filepath.Join(filepath.Dir(abs), filepath.Base(abs)+"-site")
		}
	}
	// Quote user paths rather than interpolating YAML scalars.
	conf := fmt.Sprintf("site:\n  title: My Notes\ncontent:\n  directory: %s\noutput:\n  directory: %s\npublishing:\n  mode: explicit\n  frontmatter_key: publish\n  strict: true\n", strconv.Quote(c.Content.Directory), strconv.Quote(c.Output.Directory))
	if deployment != "" {
		conf += "deployment:\n  provider: " + deployment + "\n  production_branch: main\n  preview_indexing: false\n"
	}
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(conf)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if vault == "" {
		contentDir := filepath.Join(dir, "content")
		if err = os.MkdirAll(contentDir, 0755); err != nil {
			return err
		}
		p := filepath.Join(contentDir, "index.md")
		f, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if e == nil {
			_, e = f.WriteString("---\ntitle: My Notes\npublish: true\n---\n\n# Welcome\n\nWrite in Obsidian. Publish with `vaw build`.\n\nOnly notes with `publish: true` are public.\n")
			ce := f.Close()
			if e != nil {
				return e
			}
			if ce != nil {
				return ce
			}
		} else if !os.IsExist(e) {
			return e
		}
	}
	ignore := filepath.Join(dir, ".gitignore")
	f, err = os.OpenFile(ignore, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	_, err = f.WriteString("\n# vaw generated files\ndist/\n.vaw/\n.env\n.env.*\n.DS_Store\n")
	ce := f.Close()
	if err != nil {
		return err
	}
	if ce != nil {
		return ce
	}
	if e := writeProjectFiles(dir, deployment); e != nil {
		return e
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Initialized %s with explicit publishing. Run vaw build.\nThe bootstrap lock is unconfigured: explicitly pin a published release with vaw upgrade --version vX.Y.Z before using build.sh.\n", dir)
	return nil
}

func rejectSymlinkPath(p string) error {
	abs, err := filepath.Abs(p)
	if err != nil {
		return err
	}
	for x := abs; ; x = filepath.Dir(x) {
		info, e := os.Lstat(x)
		if e == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("initialization refuses symlink path: %s", x)
		}
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if filepath.Dir(x) == x {
			break
		}
	}
	return nil
}
