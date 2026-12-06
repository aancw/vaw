package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testGenerator = "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$BUILD_LOG\"\n"

func TestBootstrapUsesAndRepairsVerifiedCache(t *testing.T) {
	project, script := bootstrapFixture(t, Hash([]byte(testGenerator)), "ok")
	if output, err := runBootstrap(script); err != nil {
		t.Fatalf("first build failed: %v\n%s", err, output)
	}
	if output, err := runBootstrap(script); err != nil {
		t.Fatalf("cached build failed: %v\n%s", err, output)
	}
	if countLines(t, filepath.Join(project, "downloads.log")) != 1 {
		t.Fatal("expected the second build to use the verified cached executable")
	}
	if countLines(t, filepath.Join(project, "builds.log")) != 2 {
		t.Fatal("expected both successful builds to execute the generator")
	}

	cached := filepath.Join(project, ".vaw", "bin", "v1.2.3", "vaw-linux-amd64")
	if err := os.WriteFile(cached, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := runBootstrap(script); err != nil {
		t.Fatalf("repair build failed: %v\n%s", err, output)
	}
	if countLines(t, filepath.Join(project, "downloads.log")) != 2 {
		t.Fatal("expected a checksum-invalid cached executable to be downloaded again")
	}
	if countLines(t, filepath.Join(project, "builds.log")) != 3 {
		t.Fatal("expected only verified binaries to execute")
	}
}

func TestBootstrapFailsClosedOnBadDownload(t *testing.T) {
	t.Run("checksum mismatch", func(t *testing.T) {
		project, script := bootstrapFixture(t, Hash([]byte("different fixture checksum")), "ok")
		output, err := runBootstrap(script)
		if err == nil || !strings.Contains(output, "checksum verification failed") {
			t.Fatalf("expected checksum failure, got err=%v output=%s", err, output)
		}
		if _, err := os.Stat(filepath.Join(project, "builds.log")); !os.IsNotExist(err) {
			t.Fatal("generator executed after a checksum failure")
		}
		if countFilesWithPrefix(t, filepath.Join(project, ".vaw", "bin", "v1.2.3"), ".download.") != 0 {
			t.Fatal("failed download left a temporary file behind")
		}
	})

	t.Run("download failure", func(t *testing.T) {
		project, script := bootstrapFixture(t, Hash([]byte(testGenerator)), "fail")
		output, err := runBootstrap(script)
		if err == nil || !strings.Contains(output, "download failed") {
			t.Fatalf("expected download failure, got err=%v output=%s", err, output)
		}
		if _, err := os.Stat(filepath.Join(project, "builds.log")); !os.IsNotExist(err) {
			t.Fatal("generator executed after a download failure")
		}
	})
}

func TestBootstrapRejectsUnconfiguredStarterLock(t *testing.T) {
	project, script := bootstrapFixture(t, Hash([]byte("unused checksum")), "ok")
	if err := os.WriteFile(filepath.Join(project, "vaw.lock"), UnconfiguredLock(), 0644); err != nil {
		t.Fatal(err)
	}
	output, err := runBootstrap(script)
	if err == nil || !strings.Contains(output, "unconfigured template") {
		t.Fatalf("expected starter lock error, got err=%v output=%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(project, "downloads.log")); !os.IsNotExist(err) {
		t.Fatal("bootstrap tried to download with an unconfigured lock")
	}
}

func TestBootstrapRejectsPlaceholderChecksums(t *testing.T) {
	project, script := bootstrapFixture(t, Hash([]byte(testGenerator)), "ok")
	path := filepath.Join(project, "vaw.lock")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := "artifact.linux-amd64=vaw-linux-amd64:" + Hash([]byte(testGenerator))
	placeholder := "artifact.linux-amd64=vaw-linux-amd64:" + strings.Repeat("0", 64)
	updated := strings.Replace(string(data), old, placeholder, 1)
	if updated == string(data) {
		t.Fatal("failed to prepare placeholder checksum fixture")
	}
	if err := os.WriteFile(path, []byte(updated), 0644); err != nil {
		t.Fatal(err)
	}
	output, err := runBootstrap(script)
	if err == nil || !strings.Contains(output, "placeholder checksum") {
		t.Fatalf("expected placeholder checksum error, got err=%v output=%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(project, "downloads.log")); !os.IsNotExist(err) {
		t.Fatal("bootstrap tried to download with a placeholder checksum")
	}
}

func bootstrapFixture(t *testing.T, checksum, curlMode string) (string, string) {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("bootstrap shell integration is supported on Linux and macOS")
	}
	project := t.TempDir()
	fakebin := filepath.Join(project, "fakebin")
	if err := os.Mkdir(fakebin, 0755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(project, "generator"), testGenerator)
	writeExecutable(t, filepath.Join(fakebin, "uname"), "#!/bin/sh\ncase \"$1\" in -s) echo Linux;; -m) echo x86_64;; *) exit 1;; esac\n")
	writeExecutable(t, filepath.Join(fakebin, "curl"), `#!/bin/sh
output=
while [ "$#" -gt 0 ]; do
  case "$1" in
    --output) output="$2"; shift 2 ;;
    --retry|--proto) shift 2 ;;
    *) shift ;;
  esac
done
printf 'download\n' >> "$DOWNLOAD_LOG"
[ "${CURL_MODE:-ok}" = fail ] && exit 7
cp "$FIXTURE_BINARY" "$output"
`)
	// Put only the utilities required by the bootstrap on PATH. Standard runner
	// directories such as /usr/bin may also contain a Go or Node installation.
	for _, tool := range []string{"bash", "chmod", "cp", "dirname", "mkdir", "mktemp", "mv", "rm", "sha256sum", "shasum"} {
		toolPath, err := exec.LookPath(tool)
		if err != nil {
			if tool == "sha256sum" || tool == "shasum" {
				continue
			}
			t.Fatalf("find required test utility %q: %v", tool, err)
		}
		if err := os.Symlink(toolPath, filepath.Join(fakebin, tool)); err != nil {
			t.Fatalf("link test utility %q: %v", tool, err)
		}
	}
	if err := os.WriteFile(filepath.Join(project, "build.sh"), BootstrapScript(), 0755); err != nil {
		t.Fatal(err)
	}
	lock := validLock()
	for i := range lock.Artifacts {
		if lock.Artifacts[i].Platform == "linux-amd64" {
			lock.Artifacts[i].SHA256 = checksum
		}
	}
	if err := WriteLock(filepath.Join(project, "vaw.lock"), lock); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakebin)
	if _, err := exec.LookPath("go"); err == nil {
		t.Fatal("test PATH unexpectedly includes Go")
	}
	if _, err := exec.LookPath("node"); err == nil {
		t.Fatal("test PATH unexpectedly includes Node.js")
	}
	t.Setenv("FIXTURE_BINARY", filepath.Join(project, "generator"))
	t.Setenv("DOWNLOAD_LOG", filepath.Join(project, "downloads.log"))
	t.Setenv("BUILD_LOG", filepath.Join(project, "builds.log"))
	t.Setenv("CURL_MODE", curlMode)
	return project, filepath.Join(project, "build.sh")
}

func runBootstrap(script string) (string, error) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		return "", err
	}
	cmd := exec.Command(bash, script)
	cmd.Dir = filepath.Dir(script)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func writeExecutable(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0755); err != nil {
		t.Fatal(err)
	}
}

func countLines(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		return 0
	}
	return strings.Count(string(data), "\n")
}

func countFilesWithPrefix(t *testing.T, dir, prefix string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) {
			count++
		}
	}
	return count
}
