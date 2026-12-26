package adp

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/smoyerx/adp/internal/semver"
)

// releaseTag is the release tag pattern adp-release.yml accepts (#3's
// design, Releases). No derived version may match it.
var releaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[1-9][0-9]*)?$`)

// V2: a build that isn't from a release tag derives its version from the
// commit Go records, a version no release tag can produce (#3's spec §2.1,
// row V2; design, Versions).
func TestV2DerivedVersion(t *testing.T) {
	const rev = "0123456789abcdef0123456789abcdef01234567"
	info := func(settings ...string) *debug.BuildInfo {
		bi := &debug.BuildInfo{}
		for i := 0; i < len(settings); i += 2 {
			bi.Settings = append(bi.Settings, debug.BuildSetting{Key: settings[i], Value: settings[i+1]})
		}
		return bi
	}
	for _, c := range []struct {
		name string
		bi   *debug.BuildInfo
		ok   bool
		want string
	}{
		{"clean commit", info("vcs.revision", rev, "vcs.modified", "false"), true, "0.0.0-dev+0123456789ab"},
		{"uncommitted changes", info("vcs.revision", rev, "vcs.modified", "true"), true, "0.0.0-dev+0123456789ab.dirty"},
		{"no git information, as in go test", info("-compiler", "gc"), true, "0.0.0-dev"},
		{"no build information", nil, false, "0.0.0-dev"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := derive(c.bi, c.ok)
			if got != c.want {
				t.Errorf("derive = %q, want %q", got, c.want)
			}
			if _, err := semver.Parse(got); err != nil {
				t.Error(err)
			}
			if releaseTag.MatchString("v" + got) {
				t.Errorf("%q could be a release tag's version", got)
			}
		})
	}
}

// With no version set by the flag, as in go test, Version derives it.
func TestVersionUnset(t *testing.T) {
	if version != "" {
		t.Skipf("this test binary was built with the version %q", version)
	}
	bi, ok := debug.ReadBuildInfo()
	if got, want := Version(), derive(bi, ok); got != want {
		t.Errorf("Version() = %q, want %q", got, want)
	}
}

// V1, for the CLI: a build with the version set by the flag, as a release
// build sets it, gives that version from adp --version and in every JSON
// document (#3's spec §3.1, row V1; design, S1's Acceptance).
func TestV1VersionFromFlag(t *testing.T) {
	if testing.Short() {
		t.Skip("builds adp")
	}
	const v = "0.1.0-rc.1"
	bin := filepath.Join(t.TempDir(), "adp")
	if out, err := exec.Command("go", "build", "-ldflags", "-X github.com/smoyerx/adp.version="+v, "-o", bin, "./cmd/adp").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "--version").Output()
	if err != nil || string(out) != v+"\n" {
		t.Errorf("adp --version: %q, %v; want %s", out, err, v)
	}
	// An argument the command refuses gives an error document offline.
	out, _ = exec.Command(bin, "implement", "not-a-number", "--json").Output()
	var doc struct{ Version string }
	if err := json.Unmarshal(out, &doc); err != nil || doc.Version != v {
		t.Errorf("adp implement --json: version %q, %v; want %s:\n%s", doc.Version, err, v, out)
	}
	// --skill-version accepts exactly that version.
	out, _ = exec.Command(bin, "implement", "not-a-number", "--json", "--skill-version", v).Output()
	if strings.Contains(string(out), "--skill-version asks for") {
		t.Errorf("--skill-version %s refused:\n%s", v, out)
	}
}
