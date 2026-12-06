package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestFileContainsAcrossBufferBoundary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "output.html")
	needle := []byte("PRIVATE_SENTINEL")
	data := append(bytes.Repeat([]byte("x"), (32<<10)-4), needle...)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	found, err := fileContains(path, needle)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("scanner missed a sentinel that crosses its read-buffer boundary")
	}
}

func TestPrivateOutputScanDoesNotReportSentinelValue(t *testing.T) {
	output := t.TempDir()
	const sentinel = "PRIVATE_SENTINEL_DO_NOT_PRINT"
	if err := os.WriteFile(filepath.Join(output, "page.html"), []byte("before "+sentinel+" after"), 0600); err != nil {
		t.Fatal(err)
	}
	err := assertPrivateSentinelAbsent(output, sentinel)
	if err == nil {
		t.Fatal("expected generated private content to be rejected")
	}
	if bytes.Contains([]byte(err.Error()), []byte(sentinel)) {
		t.Fatal("privacy diagnostic included the private sentinel value")
	}
}

func TestWriteBenchmarkPNGProducesValidImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "diagram.png")
	if err := writeBenchmarkPNG(path); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	config, err := png.DecodeConfig(file)
	if err != nil {
		t.Fatalf("decode generated benchmark attachment: %v", err)
	}
	if config.Width != 1 || config.Height != 1 {
		t.Fatalf("unexpected benchmark image dimensions: %dx%d", config.Width, config.Height)
	}
}
