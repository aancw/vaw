package release

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func validLock() *Lock {
	l := &Lock{SchemaVersion: SchemaVersion, Repository: "aancw/vaw", Version: "v1.2.3"}
	for i, platform := range supportedPlatforms {
		filename, _ := Filename(platform)
		l.Artifacts = append(l.Artifacts, Artifact{Platform: platform, Filename: filename, SHA256: fmt.Sprintf("%064x", i+1)})
	}
	return l
}

func TestLockRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vaw.lock")
	want := validLock()
	if err := WriteLock(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if formatLock(got) != formatLock(want) {
		t.Fatalf("lock round trip differs:\n%s\nwant:\n%s", formatLock(got), formatLock(want))
	}
}

func TestReadLockAcceptsCRLF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vaw.lock")
	data := strings.ReplaceAll(formatLock(validLock()), "\n", "\r\n")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLock(path); err != nil {
		t.Fatalf("CRLF lock should parse: %v", err)
	}
}

func TestReadLockRejectsUnsafeOrIncompleteLocks(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{name: "unconfigured", data: string(UnconfiguredLock())},
		{name: "placeholder version", data: strings.Replace(formatLock(validLock()), "version=v1.2.3", "version=vX.Y.Z", 1)},
		{name: "placeholder checksum", data: strings.Replace(formatLock(validLock()), fmt.Sprintf("%064x", 1), strings.Repeat("0", 64), 1)},
		{name: "duplicate", data: formatLock(validLock()) + "version=v2.0.0\n"},
		{name: "unknown field", data: formatLock(validLock()) + "untrusted=$(touch /tmp/should-not-run)\n"},
		{name: "path filename", data: strings.Replace(formatLock(validLock()), "vaw-linux-amd64:", "../vaw-linux-amd64:", 1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "vaw.lock")
			if err := os.WriteFile(path, []byte(test.data), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadLock(path); err == nil {
				t.Fatal("expected invalid lock to be rejected")
			}
		})
	}
}

func TestReadLockRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular.lock")
	link := filepath.Join(dir, "vaw.lock")
	if err := os.WriteFile(regular, []byte(formatLock(validLock())), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(regular, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := ReadLock(link); err == nil {
		t.Fatal("expected symlink lock to be rejected")
	}
	if err := WriteLock(link, validLock()); err == nil {
		t.Fatal("expected symlink lock replacement to be rejected")
	}
}

func TestResolveExactReleaseAndChecksums(t *testing.T) {
	checksums := make(map[string]string)
	manifestArtifacts := make([]map[string]string, 0, len(supportedPlatforms))
	for i, platform := range supportedPlatforms {
		filename, _ := Filename(platform)
		checksums[filename] = fmt.Sprintf("%064x", i+1)
		manifestArtifacts = append(manifestArtifacts, map[string]string{"platform": platform, "filename": filename, "sha256": checksums[filename]})
	}
	checksums[licenseFilename] = fmt.Sprintf("%064x", 100)
	checksums[dependenciesFile] = fmt.Sprintf("%064x", 101)
	checksums[noticesFilename] = fmt.Sprintf("%064x", 102)
	manifestData, err := json.Marshal(map[string]any{
		"schema_version": SchemaVersion, "repository": "aancw/vaw", "version": "v1.2.3",
		"artifacts":           manifestArtifacts,
		"license":             map[string]string{"filename": licenseFilename, "sha256": checksums[licenseFilename]},
		"dependencies":        map[string]string{"filename": dependenciesFile, "sha256": checksums[dependenciesFile]},
		"third_party_notices": map[string]string{"filename": noticesFilename, "sha256": checksums[noticesFilename]},
	})
	if err != nil {
		t.Fatal(err)
	}
	checksums[manifestFilename] = Hash(manifestData)
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-GitHub-Api-Version") != "2026-03-10" {
			t.Errorf("unexpected GitHub API version header: %q", r.Header.Get("X-GitHub-Api-Version"))
		}
		switch r.URL.Path {
		case "/api/repos/aancw/vaw/releases/tags/v1.2.3":
			assets := make([]map[string]string, 0, len(supportedPlatforms)+5)
			assets = append(assets, map[string]string{"name": "checksums.txt"})
			assets = append(assets, map[string]string{"name": manifestFilename}, map[string]string{"name": licenseFilename}, map[string]string{"name": dependenciesFile}, map[string]string{"name": noticesFilename})
			for _, platform := range supportedPlatforms {
				filename, _ := Filename(platform)
				assets = append(assets, map[string]string{"name": filename})
			}
			body, _ := json.Marshal(map[string]any{"tag_name": "v1.2.3", "assets": assets})
			return testResponse(r, http.StatusOK, body), nil
		case "/download/aancw/vaw/releases/download/v1.2.3/checksums.txt":
			var body strings.Builder
			for _, platform := range supportedPlatforms {
				filename, _ := Filename(platform)
				fmt.Fprintf(&body, "%s  %s\n", checksums[filename], filename)
			}
			for _, filename := range []string{licenseFilename, dependenciesFile, noticesFilename, manifestFilename} {
				fmt.Fprintf(&body, "%s  %s\n", checksums[filename], filename)
			}
			return testResponse(r, http.StatusOK, []byte(body.String())), nil
		case "/download/aancw/vaw/releases/download/v1.2.3/" + manifestFilename:
			return testResponse(r, http.StatusOK, manifestData), nil
		default:
			return testResponse(r, http.StatusNotFound, nil), nil
		}
	})}

	lock, err := resolve(context.Background(), "aancw/vaw", "v1.2.3", client, "https://fixture.invalid/api", "https://fixture.invalid/download")
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Validate(); err != nil {
		t.Fatal(err)
	}
	if lock.Version != "v1.2.3" || len(lock.Artifacts) != len(supportedPlatforms) {
		t.Fatalf("unexpected resolved lock: %#v", lock)
	}
	manifestData = append(manifestData, ' ')
	if _, err := resolve(context.Background(), "aancw/vaw", "v1.2.3", client, "https://fixture.invalid/api", "https://fixture.invalid/download"); err == nil || !strings.Contains(err.Error(), "manifest.json checksum") {
		t.Fatalf("expected modified release manifest to fail integrity verification, got %v", err)
	}
}

func TestResolveRejectsDraftAndInvalidChecksums(t *testing.T) {
	t.Run("draft release", func(t *testing.T) {
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			body, _ := json.Marshal(map[string]any{"tag_name": "v1.2.3", "draft": true})
			return testResponse(r, http.StatusOK, body), nil
		})}
		if _, err := resolve(context.Background(), "aancw/vaw", "v1.2.3", client, "https://fixture.invalid", "https://fixture.invalid"); err == nil {
			t.Fatal("expected draft release to be rejected")
		}
	})

	t.Run("bad checksum line", func(t *testing.T) {
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.Contains(r.URL.Path, "/releases/tags/") {
				assets := []map[string]string{{"name": "checksums.txt"}, {"name": manifestFilename}, {"name": licenseFilename}, {"name": dependenciesFile}, {"name": noticesFilename}}
				for _, platform := range supportedPlatforms {
					filename, _ := Filename(platform)
					assets = append(assets, map[string]string{"name": filename})
				}
				body, _ := json.Marshal(map[string]any{"tag_name": "v1.2.3", "assets": assets})
				return testResponse(r, http.StatusOK, body), nil
			}
			return testResponse(r, http.StatusOK, []byte("REPLACE_WITH_CHECKSUM  vaw-linux-amd64\n")), nil
		})}
		if _, err := resolve(context.Background(), "aancw/vaw", "v1.2.3", client, "https://fixture.invalid", "https://fixture.invalid"); err == nil {
			t.Fatal("expected invalid checksum manifest to be rejected")
		}
	})
}

func TestResolveRejectsUnsafeRepositoryAndVersionBeforeRequest(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input must be rejected before an HTTP request")
		return nil, nil
	})}
	for _, test := range []struct {
		repository string
		version    string
	}{
		{repository: "aancw/../other", version: "v1.2.3"},
		{repository: "aancw/vaw", version: "v1.2.3/../../other"},
		{repository: "aancw/vaw", version: "latest"},
	} {
		if _, err := resolve(context.Background(), test.repository, test.version, client, "https://fixture.invalid", "https://fixture.invalid"); err == nil {
			t.Fatalf("expected invalid repository/version to fail: %#v", test)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func testResponse(request *http.Request, status int, body []byte) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), Request: request}
}

func TestBootstrapScriptMatchesStarter(t *testing.T) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate test source")
	}
	starter, err := os.ReadFile(filepath.Join(filepath.Dir(source), "../../starter/build.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if string(starter) != string(BootstrapScript()) {
		t.Fatal("starter/build.sh differs from the script embedded for `vaw init`")
	}
}
