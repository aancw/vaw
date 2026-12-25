// vaw-bench creates a deterministic synthetic vault and records local build
// measurements. It is a developer tool; normal generation does not need it.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/aancw/vaw/internal/builder"
	"github.com/aancw/vaw/internal/config"
)

type metrics struct {
	Notes                int     `json:"notes"`
	ColdBuildMS          float64 `json:"cold_build_ms"`
	WarmBuildMS          float64 `json:"warm_build_ms"`
	ChangedNoteBuildMS   float64 `json:"changed_note_build_ms"`
	ColdCacheHit         bool    `json:"cold_cache_hit"`
	WarmCacheHit         bool    `json:"warm_cache_hit"`
	ChangedCacheHit      bool    `json:"changed_cache_hit"`
	PageHits             int     `json:"page_hits"`
	PageMisses           int     `json:"page_misses"`
	PeakHeapBytes        uint64  `json:"peak_heap_bytes_sampled"`
	TotalAllocBytes      uint64  `json:"total_alloc_bytes"`
	GeneratedFiles       int64   `json:"generated_files"`
	OutputBytes          int64   `json:"output_bytes"`
	SearchIndexBytes     int64   `json:"search_index_bytes"`
	SearchIndexAvailable bool    `json:"search_index_available"`
	GraphBytes           int64   `json:"graph_bytes"`
	GraphAvailable       bool    `json:"graph_available"`
}

type report struct {
	SchemaVersion int       `json:"schema_version"`
	GeneratedAt   string    `json:"generated_at_utc"`
	GoVersion     string    `json:"go_version"`
	GOOS          string    `json:"goos"`
	GOARCH        string    `json:"goarch"`
	Results       []metrics `json:"results"`
}

func main() {
	sizesFlag := flag.String("sizes", "100,1000,10000,50000", "comma-separated note counts (max 50000)")
	outputFlag := flag.String("json", "", "write JSON report to this path (default stdout)")
	flag.Parse()
	sizes, err := parseSizes(*sizesFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vaw-bench:", err)
		os.Exit(2)
	}
	if err := execute(sizes, *outputFlag); err != nil {
		fmt.Fprintln(os.Stderr, "vaw-bench:", err)
		os.Exit(1)
	}
}

func parseSizes(raw string) ([]int, error) {
	var sizes []int
	seen := make(map[int]bool)
	for _, part := range strings.Split(raw, ",") {
		value, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || value < 1 || value > 50000 {
			return nil, fmt.Errorf("invalid note count %q: expected 1..50000", part)
		}
		if !seen[value] {
			seen[value] = true
			sizes = append(sizes, value)
		}
	}
	if len(sizes) == 0 {
		return nil, errors.New("at least one size is required")
	}
	sort.Ints(sizes)
	return sizes, nil
}

func execute(sizes []int, output string) error {
	root, err := os.MkdirTemp("", "vaw-bench-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	result := report{SchemaVersion: 1, GeneratedAt: time.Now().UTC().Format(time.RFC3339), GoVersion: runtime.Version(), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
	for _, size := range sizes {
		row, err := benchmarkSize(root, size)
		if err != nil {
			return fmt.Errorf("%d notes: %w", size, err)
		}
		result.Results = append(result.Results, row)
	}
	var target *os.File
	if output == "" {
		target = os.Stdout
	} else {
		target, err = os.Create(output)
		if err != nil {
			return err
		}
		defer target.Close()
	}
	encoder := json.NewEncoder(target)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}

func benchmarkSize(root string, count int) (metrics, error) {
	work := filepath.Join(root, fmt.Sprintf("vault-%d", count))
	vault := filepath.Join(work, "content")
	output := filepath.Join(work, "dist")
	if err := os.MkdirAll(vault, 0755); err != nil {
		return metrics{}, err
	}
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("note-%05d.md", i)
		var body strings.Builder
		fmt.Fprintf(&body, "---\ntitle: Note %d\npublish: true\ntags: [benchmark, synthetic]\n---\n\n# Note %d\n\nSynthetic technical note %d with deterministic content.\n", i, i, i)
		if i > 0 {
			fmt.Fprintf(&body, "\nSee [[note-%05d]] for the previous entry.\n", i-1)
		}
		if i == 0 {
			body.WriteString("\n![[diagram.png]]\n")
		}
		body.WriteString("\n```go\nfunc value() int { return 42 }\n```\n")
		if err := os.WriteFile(filepath.Join(vault, name), []byte(body.String()), 0644); err != nil {
			return metrics{}, err
		}
	}
	if err := writeBenchmarkPNG(filepath.Join(vault, "diagram.png")); err != nil {
		return metrics{}, err
	}
	sentinel := fmt.Sprintf("vaw-private-sentinel-%d-7c2e1c", count)
	private := "---\ntitle: Private benchmark note\npublish: false\n---\n\n" + sentinel + "\n"
	if err := os.WriteFile(filepath.Join(vault, "private-note.md"), []byte(private), 0644); err != nil {
		return metrics{}, err
	}
	cfg := config.Defaults()
	cfg.Content.Directory = vault
	cfg.Output.Directory = output
	cfg.Build.CacheDirectory = filepath.Join(work, "cache")
	var row metrics
	row.Notes = count
	var peak atomic.Uint64
	stop := make(chan struct{})
	done := make(chan struct{})
	go sampleHeap(&peak, stop, done)
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	cold, err := builder.Build(cfg)
	if err != nil {
		close(stop)
		<-done
		return metrics{}, err
	}
	row.ColdBuildMS = elapsedMS(start)
	row.ColdCacheHit = cold.CacheHit
	if err := assertPrivateSentinelAbsent(output, sentinel); err != nil {
		close(stop)
		<-done
		return metrics{}, err
	}
	start = time.Now()
	warm, err := builder.Build(cfg)
	if err != nil {
		close(stop)
		<-done
		return metrics{}, err
	}
	row.WarmBuildMS = elapsedMS(start)
	row.WarmCacheHit = warm.CacheHit
	if err := assertPrivateSentinelAbsent(output, sentinel); err != nil {
		close(stop)
		<-done
		return metrics{}, err
	}
	// Change one note and record whether the current cache can reuse the build.
	last := filepath.Join(vault, fmt.Sprintf("note-%05d.md", count-1))
	file, err := os.OpenFile(last, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		close(stop)
		<-done
		return metrics{}, err
	}
	if _, err = file.WriteString("\nUpdated benchmark sentinel.\n"); err != nil {
		_ = file.Close()
		close(stop)
		<-done
		return metrics{}, err
	}
	if err = file.Close(); err != nil {
		close(stop)
		<-done
		return metrics{}, err
	}
	start = time.Now()
	changed, err := builder.Build(cfg)
	if err != nil {
		close(stop)
		<-done
		return metrics{}, err
	}
	row.ChangedNoteBuildMS = elapsedMS(start)
	row.PageHits, row.PageMisses = changed.PageHits, changed.PageMisses
	if err := assertPrivateSentinelAbsent(output, sentinel); err != nil {
		close(stop)
		<-done
		return metrics{}, err
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	row.TotalAllocBytes = after.TotalAlloc - before.TotalAlloc
	recordPeak(&peak)
	close(stop)
	<-done
	row.PeakHeapBytes = peak.Load()
	if err := filepath.WalkDir(output, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		row.GeneratedFiles++
		row.OutputBytes += info.Size()
		return nil
	}); err != nil {
		return metrics{}, err
	}
	row.SearchIndexBytes, row.SearchIndexAvailable, err = measureTree(filepath.Join(output, "search"))
	if err != nil {
		return metrics{}, err
	}
	row.GraphBytes, row.GraphAvailable, err = measureTree(filepath.Join(output, "graph"))
	if err != nil {
		return metrics{}, err
	}
	return row, nil
}

func writeBenchmarkPNG(path string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	imageData := image.NewRGBA(image.Rect(0, 0, 1, 1))
	imageData.SetRGBA(0, 0, color.RGBA{R: 100, G: 116, B: 139, A: 255})
	if err = png.Encode(file, imageData); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func elapsedMS(start time.Time) float64 {
	return float64(time.Since(start)) / float64(time.Millisecond)
}

func measureTree(root string) (int64, bool, error) {
	info, err := os.Stat(root)
	if os.IsNotExist(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if !info.IsDir() {
		return 0, false, fmt.Errorf("index path is not a directory")
	}
	var size int64
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("index contains a symlink")
		}
		file, err := entry.Info()
		if err != nil {
			return err
		}
		if file.Mode().IsRegular() {
			size += file.Size()
		}
		return nil
	})
	return size, true, err
}

func assertPrivateSentinelAbsent(output, sentinel string) error {
	needle := []byte(sentinel)
	return filepath.WalkDir(output, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("generated output contains a symlink")
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		found, err := fileContains(path, needle)
		if err != nil {
			return err
		}
		if found {
			rel, _ := filepath.Rel(output, path)
			return fmt.Errorf("private content sentinel found in generated output file %q", filepath.ToSlash(rel))
		}
		return nil
	})
}

func fileContains(path string, needle []byte) (bool, error) {
	if len(needle) == 0 {
		return true, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()
	buffer := make([]byte, 32<<10)
	tail := make([]byte, 0, len(needle)-1)
	for {
		n, readErr := file.Read(buffer)
		if n > 0 {
			window := make([]byte, 0, len(tail)+n)
			window = append(window, tail...)
			window = append(window, buffer[:n]...)
			if bytes.Contains(window, needle) {
				return true, nil
			}
			keep := len(needle) - 1
			if keep > len(window) {
				keep = len(window)
			}
			tail = append(tail[:0], window[len(window)-keep:]...)
		}
		if readErr == io.EOF {
			return false, nil
		}
		if readErr != nil {
			return false, readErr
		}
	}
}

func sampleHeap(maximum *atomic.Uint64, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	recordPeak(maximum)
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			recordPeak(maximum)
		case <-stop:
			return
		}
	}
}

func recordPeak(maximum *atomic.Uint64) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	for old := maximum.Load(); mem.HeapAlloc > old; old = maximum.Load() {
		if maximum.CompareAndSwap(old, mem.HeapAlloc) {
			return
		}
	}
}
