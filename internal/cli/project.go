package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/aancw/vaw/internal/builder"
	"github.com/aancw/vaw/internal/config"
	"github.com/aancw/vaw/internal/release"
	"github.com/spf13/cobra"
)

func projectCommands(root *cobra.Command, load func() (config.Config, error), filename *string, jsonOutput *bool, installed string) {
	var requested, repository string
	var check bool
	upgrade := &cobra.Command{Use: "upgrade", Short: "Pin a requested generator release without replacing this executable", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		lockPath := filepath.Join(filepath.Dir(*filename), "vaw.lock")
		previous, e := release.ReadLock(lockPath)
		if !cmd.Flags().Changed("repository") && e == nil {
			repository = previous.Repository
		}
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			data, readErr := os.ReadFile(lockPath)
			if readErr == nil && !bytes.Equal(bytes.TrimSpace(data), bytes.TrimSpace(release.UnconfiguredLock())) && !cmd.Flags().Changed("repository") {
				return fmt.Errorf("existing lock is invalid; review it or explicitly supply --repository: %w", e)
			}
		}
		if requested == "" {
			if !check || previous == nil {
				return fmt.Errorf("--version requires an exact release tag (for example v0.1.0)")
			}
			requested = previous.Version
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), 30*time.Second)
		defer cancel()
		next, e := release.Resolve(ctx, repository, requested)
		if e != nil {
			return e
		}
		if check {
			if previous != nil && previous.Version == requested {
				a, _ := json.Marshal(previous)
				b, _ := json.Marshal(next)
				if !bytes.Equal(a, b) {
					return fmt.Errorf("release integrity metadata differs from the committed lock; review the release before updating")
				}
			}
			return emit(cmd, *jsonOutput, map[string]any{"available": true, "repository": repository, "version": requested}, "Requested release is available; installed executable and project lock unchanged.")
		}
		if e = release.WriteLock(lockPath, next); e != nil {
			return e
		}
		oldVersion := "unconfigured"
		if previous != nil {
			oldVersion = previous.Version
		}
		return emit(cmd, *jsonOutput, map[string]any{"previous_version": oldVersion, "pinned_version": requested, "lock": lockPath, "installed_version": installed}, fmt.Sprintf("Updated project pin %s → %s in %s. Installed executable remains %s.", oldVersion, requested, lockPath, installed))
	}}
	upgrade.Flags().StringVar(&requested, "version", "", "Exact published release tag")
	upgrade.Flags().StringVar(&repository, "repository", "aancw/vaw", "GitHub release repository")
	upgrade.Flags().BoolVar(&check, "check", false, "Check requested or currently pinned release without changing files")
	root.AddCommand(upgrade)
	root.AddCommand(&cobra.Command{Use: "doctor", Short: "Check local publishing readiness without network access", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		c, e := load()
		if e != nil {
			return e
		}
		if e = c.Validate(); e != nil {
			return e
		}
		site, e := builder.Analyze(c)
		if e != nil {
			return e
		}
		lock, lockErr := release.ReadLock(filepath.Join(filepath.Dir(*filename), "vaw.lock"))
		pin := "unconfigured"
		if lock != nil {
			pin = lock.Version
		}
		summary := map[string]any{"installed_version": installed, "platform": runtime.GOOS + "-" + runtime.GOARCH, "pinned_version": pin, "public_notes": len(site.Notes), "diagnostics": site.Diagnostics, "release_pin_valid": lockErr == nil, "network_used": false}
		text := fmt.Sprintf("Installed: %s (%s/%s)\nPublic notes: %d; diagnostics: %d\nProject pin: %s", installed, runtime.GOOS, runtime.GOARCH, len(site.Notes), len(site.Diagnostics), pin)
		if lockErr != nil {
			text += "\nPin a published release with vaw upgrade --version vX.Y.Z before using build.sh."
		}
		return emit(cmd, *jsonOutput, summary, text)
	}})
}

func emit(cmd *cobra.Command, jsonOutput bool, value any, message string) error {
	if jsonOutput {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(value)
	}
	_, e := fmt.Fprintln(cmd.OutOrStdout(), message)
	return e
}

func projectFiles(dir, deployment string) (map[string][]byte, error) {
	provider := deployment
	if provider == "cloudflare" {
		provider = "cloudflare-pages"
	}
	if provider != "" && provider != "cloudflare-pages" && provider != "cloudflare-workers" && provider != "github-pages" && provider != "static" {
		return nil, fmt.Errorf("unsupported deployment %q", deployment)
	}
	instructions := "# Publishing notes\n\nEdit public notes in content/ with Obsidian. Run `vaw serve --no-open` locally.\n\nPin an existing published generator release with `vaw upgrade --version vX.Y.Z`, review and commit vaw.lock, then use `bash build.sh` in CI. The bootstrap verifies committed checksums before execution. No Go or Node is needed in content repositories.\n\n"
	switch provider {
	case "cloudflare-pages":
		instructions += "Cloudflare Pages: framework None, production branch main, build command bash build.sh, output dist. Connect the repository through the dashboard; future pushes trigger builds.\n\n"
	case "cloudflare-workers":
		instructions += "Workers Static Assets: generate dist/ with bash build.sh and configure assets.directory to dist. No Worker script is needed for ordinary static hosting.\n\n"
	case "github-pages":
		instructions += "GitHub Pages: configure a custom Pages workflow that runs bash build.sh, uploads dist as a Pages artifact and deploys with the official Pages action. Set site.base_url to the project subpath before building.\n\n"
	default:
		instructions += "Upload the generated dist/ directory to any static host with directory-index serving. No SPA fallback or production backend is needed.\n\n"
	}
	instructions += "Preview URLs are public unless the host enforces access control. Publishing filters do not protect Git history. Use a dedicated public-content repository or controlled private repository.\n"
	files := map[string][]byte{"vaw.lock": release.UnconfiguredLock(), "build.sh": release.BootstrapScript(), "README.md": []byte(instructions)}
	if _, e := os.Lstat(filepath.Join(dir, "README.md")); e == nil {
		files["VAW.md"] = files["README.md"]
		delete(files, "README.md")
	}
	for name := range files {
		p := filepath.Join(dir, name)
		if e := rejectSymlinkPath(p); e != nil {
			return nil, e
		}
		if _, e := os.Lstat(p); e == nil {
			return nil, fmt.Errorf("initialization refuses to overwrite %s", p)
		} else if !os.IsNotExist(e) {
			return nil, e
		}
	}
	return files, nil
}

func writeProjectFiles(dir, deployment string) error {
	files, e := projectFiles(dir, deployment)
	if e != nil {
		return e
	}
	for _, name := range []string{"vaw.lock", "build.sh", "README.md", "VAW.md"} {
		data, ok := files[name]
		if !ok {
			continue
		}
		mode := os.FileMode(0644)
		if name == "build.sh" {
			mode = 0755
		}
		f, e := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if e != nil {
			return e
		}
		_, e = f.Write(data)
		ce := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	return nil
}
