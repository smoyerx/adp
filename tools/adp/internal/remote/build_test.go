package remote

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// testArchive is a tar.gz holding one file, adp, with content.
func testArchive(t *testing.T, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct{ name, body string }{{"README.md", "readme"}, {"adp", content}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(f.body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// testDist is the zip of an adp-dist artifact: files by name.
func testDist(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	zw.Close()
	return buf.Bytes()
}

// platformArchive is the archive name for the platform the test runs on.
func platformArchive(version string) string {
	return fmt.Sprintf("adp_%s_%s_%s.tar.gz", version, runtime.GOOS, runtime.GOARCH)
}

// goodDist is a build of 0.0.0-dev+abc for this platform and one other,
// with a checksums file for both.
func goodDist(t *testing.T) []byte {
	mine := testArchive(t, "the adp binary")
	other := testArchive(t, "another platform's adp")
	name := platformArchive("0.0.0-dev+abc")
	sums := fmt.Sprintf("%x  %s\n%x  adp_0.0.0-dev+abc_plan9_mips.tar.gz\n", sha256.Sum256(mine), name, sha256.Sum256(other))
	return testDist(t, map[string][]byte{name: mine, "adp_0.0.0-dev+abc_plan9_mips.tar.gz": other, "checksums.txt": []byte(sums)})
}

// buildRoutes answers the artifact list of home run 555 with adp-dist, id
// 66, and its download with zip.
func buildRoutes(f *fakeGitHub, expired bool, zip []byte) {
	f.on("GET /repos/home-owner/home/actions/runs/555/artifacts", 200, map[string]any{"total_count": 1,
		"artifacts": []any{map[string]any{"id": 66, "name": BuildArtifact, "expired": expired}}})
	f.routes["GET /repos/home-owner/home/actions/artifacts/66/zip"] = fakeAnswer{200, string(zip)}
}

func newBuildRun(t *testing.T, f *fakeGitHub) *Run {
	r := newRun(t, f, &fakeCommands{})
	r.BuildRun = "555"
	return r
}

// The build is downloaded with a dispatch-App token for the home
// repository that can only read Actions, checked against the checksums
// file, and adp unpacked from this platform's archive.
func TestFetchBuild(t *testing.T) {
	f := newFakeGitHub(t)
	installEverything(f)
	buildRoutes(f, false, goodDist(t))
	dir := t.TempDir()
	bin, err := newBuildRun(t, f).fetchBuild(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if bin != filepath.Join(dir, "adp") {
		t.Errorf("bin %q", bin)
	}
	data, err := os.ReadFile(bin)
	if err != nil || string(data) != "the adp binary" {
		t.Errorf("adp is %q, %v", data, err)
	}
	if fi, err := os.Stat(bin); err != nil || fi.Mode()&0o100 == 0 {
		t.Errorf("adp isn't executable: %v", err)
	}
	toks := f.requests("POST /app/installations/202/access_tokens")
	if len(toks) != 1 {
		t.Fatalf("minted %d home tokens, want 1", len(toks))
	}
	b := body(t, toks[0])
	if fmt.Sprint(b["permissions"]) != "map[actions:read]" || fmt.Sprint(b["repositories"]) != "[home]" {
		t.Errorf("the token's request %v, want actions: read on home only", b)
	}
	for _, req := range f.requests("GET /repos/home-owner/home/actions/") {
		if req.Auth != "token tok-202" {
			t.Errorf("%s %s authenticated with %q", req.Method, req.Path, req.Auth)
		}
	}
}

// Every way the build can be missing or wrong is an error naming it,
// which the run reports as an infrastructure failure.
func TestFetchBuildFails(t *testing.T) {
	name := platformArchive("0.0.0-dev+abc")
	archive := testArchive(t, "the adp binary")
	sum := fmt.Sprintf("%x  %s\n", sha256.Sum256(archive), name)
	for _, tc := range []struct {
		desc    string
		route   func(*fakeGitHub)
		wantErr string
	}{
		{"no artifact", func(f *fakeGitHub) {
			f.on("GET /repos/home-owner/home/actions/runs/555/artifacts", 200, map[string]any{"total_count": 0, "artifacts": []any{}})
		}, "no artifact adp-dist"},
		{"expired", func(f *fakeGitHub) { buildRoutes(f, true, goodDist(t)) }, "expired"},
		{"checksum mismatch", func(f *fakeGitHub) {
			bad := fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("other")), name)
			buildRoutes(f, false, testDist(t, map[string][]byte{name: archive, "checksums.txt": []byte(bad)}))
		}, "doesn't match"},
		{"no archive for this platform", func(f *fakeGitHub) {
			buildRoutes(f, false, testDist(t, map[string][]byte{"adp_0.0.0-dev+abc_plan9_mips.tar.gz": archive, "checksums.txt": []byte(sum)}))
		}, "no archive for " + runtime.GOOS + "/" + runtime.GOARCH},
		{"no checksums file", func(f *fakeGitHub) {
			buildRoutes(f, false, testDist(t, map[string][]byte{name: archive}))
		}, "no checksums.txt"},
		{"no checksum line", func(f *fakeGitHub) {
			buildRoutes(f, false, testDist(t, map[string][]byte{name: archive, "checksums.txt": []byte("")}))
		}, "has no line for " + name},
		{"no adp in the archive", func(f *fakeGitHub) {
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			tar.NewWriter(gz).Close()
			gz.Close()
			empty := buf.Bytes()
			buildRoutes(f, false, testDist(t, map[string][]byte{name: empty, "checksums.txt": []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(empty), name))}))
		}, "no adp"},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			f := newFakeGitHub(t)
			installEverything(f)
			tc.route(f)
			_, err := newBuildRun(t, f).fetchBuild(ctx, t.TempDir())
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("err %v, want one saying %q", err, tc.wantErr)
			}
		})
	}
}
