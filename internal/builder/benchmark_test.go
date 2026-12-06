package builder

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/aancw/vaw/internal/config"
)

// BenchmarkBuildCacheHit100Notes measures the cache verification path using a
// fixed-size vault. The comprehensive cold/warm/changed-output measurements
// live in cmd/vaw-bench and can be captured as JSON.
func BenchmarkBuildCacheHit100Notes(b *testing.B) {
	work, err := filepath.EvalSymlinks(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	vault := filepath.Join(work, "content")
	if err := os.MkdirAll(vault, 0755); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		body := fmt.Sprintf("---\ntitle: Note %03d\npublish: true\n---\n\n# Note %03d\n\nSee [[note-%03d]].\n", i, i, (i+99)%100)
		if err := os.WriteFile(filepath.Join(vault, fmt.Sprintf("note-%03d.md", i)), []byte(body), 0644); err != nil {
			b.Fatal(err)
		}
	}
	cfg := config.Defaults()
	cfg.Content.Directory = vault
	cfg.Output.Directory = filepath.Join(work, "dist")
	cfg.Build.CacheDirectory = filepath.Join(work, "cache")
	if _, err := Build(cfg); err != nil {
		b.Fatal(err)
	}
	result, err := Build(cfg)
	if err != nil {
		b.Fatal(err)
	}
	if !result.CacheHit {
		b.Fatal("second build did not hit the unchanged-output cache")
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := Build(cfg)
		if err != nil {
			b.Fatal(err)
		}
		if !result.CacheHit {
			b.Fatal("unchanged build did not hit the cache")
		}
	}
}
