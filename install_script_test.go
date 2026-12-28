package adp_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/bundle"
)

// fakeGh stands in for gh. It serves the releases in $FAKE/releases/<tag>/,
// each its files and, if it has a valid attestation, the file attested, and
// logs each call to $FAKE/log. $FAKE/latest names the latest stable
// release. It answers as gh does: an unknown command's --help exits 0, with
// the parent command's help.
const fakeGh = `#!/bin/sh
printf '%s\n' "$*" >>"$FAKE/log"
no_release() { echo "release not found" >&2; exit 1; }
repo() {
	while [ $# -gt 0 ]; do
		if [ "$1" = -R ]; then [ "$2" = "github.com/$REPO" ] && return 0; fi
		shift
	done
	echo "the call doesn't name github.com/$REPO" >&2
	exit 1
}
case "$1 $2" in
"auth token")
	[ ! -e "$FAKE/logged-out" ] || { echo "no oauth token found for github.com" >&2; exit 1; }
	echo a-token ;;
"release verify-asset")
	if [ -e "$FAKE/old" ]; then
		[ "$3" = --help ] && { echo "Manage releases"; exit 0; }
		echo 'unknown command "verify-asset" for "gh release"' >&2; exit 1
	fi
	[ "$3" = --help ] && { echo "  gh release verify-asset [<tag>] <file-path> [flags]"; exit 0; }
	repo "$@"
	[ -e "$FAKE/releases/$3/attested" ] || { echo "no attestations found for tag $3" >&2; exit 1; }
	cmp -s "$4" "$FAKE/releases/$3/${4##*/}" || { echo "digest mismatch" >&2; exit 1; } ;;
"release view")
	repo "$@"
	[ -e "$FAKE/latest" ] || no_release
	cat "$FAKE/latest" ;;
"release download")
	repo "$@"
	from=$FAKE/releases/$3
	[ -d "$from" ] || no_release
	shift 3
	files=
	while [ $# -gt 0 ]; do
		case $1 in
		--pattern) files="$files $2"; shift 2 ;;
		--dir) to=$2; shift 2 ;;
		*) shift ;;
		esac
	done
	for f in $files; do [ ! -e "$from/$f" ] || cp "$from/$f" "$to/"; done ;;
*) echo "unexpected call: gh $*" >&2; exit 1 ;;
esac
`

// scriptTools is everything the script and fakeGh run, besides gh.
var scriptTools = []string{"sh", "awk", "cat", "chmod", "cmp", "cp", "dirname", "grep", "mkdir", "mktemp", "mv", "rm", "tar", "gzip"}

// scriptEnv is a home, a repository and a PATH for one run of install.sh.
// PATH holds only the tools the script needs, the stand-in gh and
// ~/.local/bin, so no gh or adp of the machine's is found.
type scriptEnv struct {
	t                     *testing.T
	home, repo, tools, gh string
	path                  []string
	script, cwd, localBin string
}

func fakeAdp(version string) []byte { return []byte("#!/bin/sh\necho " + version + "\n") }

// newScriptEnv is the base state of the spec's scenarios: committed
// skills at 0.2.0 with .adp/install.sh, gh logged in, ~/.local/bin on PATH,
// no adp installed, and releases 0.2.0, 0.3.0 and 0.4.0-rc.1.
func newScriptEnv(t *testing.T) *scriptEnv {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &scriptEnv{t: t, home: filepath.Join(root, "home"), repo: filepath.Join(root, "repo"),
		tools: filepath.Join(root, "tools"), gh: filepath.Join(root, "gh")}
	e.localBin = filepath.Join(e.home, ".local", "bin")
	e.path = []string{e.localBin, e.tools}
	e.cwd = e.repo
	for _, d := range []string{e.home, e.repo, e.tools, e.gh} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := func(name string) bool {
		p, err := exec.LookPath(name)
		if err != nil {
			return false
		}
		if err := os.Symlink(p, filepath.Join(e.tools, name)); err != nil {
			t.Fatal(err)
		}
		return true
	}
	for _, name := range scriptTools {
		if !link(name) {
			t.Fatalf("%s isn't installed", name)
		}
	}
	if !link("sha256sum") {
		// macOS's shasum is a Perl script, which finds its own perl.
		if !link("shasum") {
			t.Fatal("neither sha256sum nor shasum is installed")
		}
	}
	e.write(filepath.Join(e.tools, "gh"), []byte(fakeGh), 0o755)
	e.platform(map[string]string{"linux": "Linux", "darwin": "Darwin"}[runtime.GOOS],
		map[string]string{"amd64": "x86_64", "arm64": "arm64"}[runtime.GOARCH], false)

	data, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	e.script = filepath.Join(e.repo, ".adp", "install.sh")
	e.write(e.script, data, 0o755)
	e.skill("adp-list", "0.2.0")
	e.skill("adp-spec", "0.2.0")
	for _, v := range []string{"0.2.0", "0.3.0", "0.4.0-rc.1"} {
		e.release(v)
	}
	e.write(filepath.Join(e.gh, "latest"), []byte("v0.3.0\n"), 0o644)
	return e
}

func (e *scriptEnv) write(p string, data []byte, mode os.FileMode) {
	e.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, data, mode); err != nil {
		e.t.Fatal(err)
	}
}

func (e *scriptEnv) remove(p string) {
	e.t.Helper()
	if err := os.RemoveAll(p); err != nil {
		e.t.Fatal(err)
	}
}

// skill commits a skill whose frontmatter names version, as adp install
// writes it.
func (e *scriptEnv) skill(name, version string) {
	e.write(filepath.Join(e.repo, ".agents", "skills", name, "SKILL.md"),
		[]byte("---\nname: "+name+"\nmetadata:\n  adp-version: \""+version+"\"\n---\n\n  adp-version: \"9.9.9\"\n"), 0o644)
}

// platform makes uname answer for a platform. translated is an x64 shell
// on an Apple Silicon Mac.
func (e *scriptEnv) platform(system, machine string, translated bool) {
	e.write(filepath.Join(e.tools, "uname"), []byte("#!/bin/sh\ncase $1 in -s) echo "+system+" ;; -m) echo "+machine+" ;; esac\n"), 0o755)
	sysctl := "#!/bin/sh\nexit 1\n"
	if translated {
		sysctl = "#!/bin/sh\necho 1\n"
	}
	e.write(filepath.Join(e.tools, "sysctl"), []byte(sysctl), 0o755)
}

// release publishes version for every platform, attested. Each platform's
// adp gives the version, and names its platform in a comment.
func (e *scriptEnv) release(version string) {
	e.t.Helper()
	dir := filepath.Join(e.gh, "releases", "v"+version)
	var sums strings.Builder
	for _, platform := range []string{"linux_amd64", "linux_arm64", "darwin_amd64", "darwin_arm64"} {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		tw := tar.NewWriter(zw)
		bin := append(fakeAdp(version), "# "+platform+"\n"...)
		for _, f := range []struct {
			name string
			data []byte
		}{{"LICENSE", []byte("terms\n")}, {"adp", bin}} {
			if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.data))}); err != nil {
				e.t.Fatal(err)
			}
			if _, err := tw.Write(f.data); err != nil {
				e.t.Fatal(err)
			}
		}
		if err := tw.Close(); err != nil {
			e.t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			e.t.Fatal(err)
		}
		name := "adp_" + version + "_" + platform + ".tar.gz"
		e.write(filepath.Join(dir, name), buf.Bytes(), 0o644)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(buf.Bytes()), name)
	}
	e.write(filepath.Join(dir, "checksums.txt"), []byte(sums.String()), 0o644)
	e.write(filepath.Join(dir, "attested"), nil, 0o644)
}

// run runs the script with sh, and gives its output and whether it exited 0.
// Any exit status but 0 and 1 fails the test.
func (e *scriptEnv) run(args ...string) (string, bool) {
	e.t.Helper()
	cmd := exec.Command(filepath.Join(e.tools, "sh"), append([]string{e.script}, args...)...)
	cmd.Dir = e.cwd
	cmd.Env = []string{"HOME=" + e.home, "PATH=" + strings.Join(e.path, ":"), "FAKE=" + e.gh, "REPO=" + scriptRepository(e.t), "GH_HOST=elsewhere.example"}
	out, err := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 0 && code != 1 {
		e.t.Fatalf("exit status %d, %v:\n%s", code, err, out)
	}
	return string(out), err == nil
}

// calls is the stand-in gh's log.
func (e *scriptEnv) calls() string {
	data, err := os.ReadFile(filepath.Join(e.gh, "log"))
	if err != nil && !os.IsNotExist(err) {
		e.t.Fatal(err)
	}
	return string(data)
}

// files lists what's under dirs, with each file's mode and content.
func (e *scriptEnv) files(dirs ...string) []string {
	e.t.Helper()
	var out []string
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			info, err := d.Info()
			out = append(out, fmt.Sprintf("%s %v %s", p, info.Mode(), data))
			return err
		})
		if err != nil {
			e.t.Fatal(err)
		}
	}
	return out
}

// installed checks that the adp at p gives version.
func (e *scriptEnv) installed(p, version string) {
	e.t.Helper()
	out, err := exec.Command(p, "--version").Output()
	if err != nil || strings.TrimSpace(string(out)) != version {
		e.t.Errorf("%s --version: %q, %v; want %s", p, out, err, version)
	}
}

func scriptRepository(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^REPOSITORY=(\S+)$`).FindAllSubmatch(data, -1)
	if len(m) != 1 {
		t.Fatalf("install.sh has %d REPOSITORY lines, want 1", len(m))
	}
	return string(m[0][1])
}

// The install script's scenarios, S1 to S16 (#288's spec §3.1).
func TestInstallScript(t *testing.T) {
	const otherTool = "tool/adp/0.1.0" // a tool manager's directory, in the home
	withLocal := func(version string) func(*scriptEnv) {
		return func(e *scriptEnv) { e.write(filepath.Join(e.localBin, "adp"), fakeAdp(version), 0o755) }
	}
	noSkills := func(e *scriptEnv) { e.remove(filepath.Join(e.repo, ".agents")) }
	withOther := func(e *scriptEnv) {
		dir := filepath.Join(e.home, otherTool)
		e.write(filepath.Join(dir, "adp"), fakeAdp("0.1.0"), 0o755)
		e.path = append([]string{dir}, e.path...)
	}
	all := func(fs ...func(*scriptEnv)) func(*scriptEnv) {
		return func(e *scriptEnv) {
			for _, f := range fs {
				f(e)
			}
		}
	}

	for _, c := range []struct {
		name  string
		given func(*scriptEnv)
		args  []string
		// want is the version then in ~/.local/bin, or in the directory in
		// into, under the repository. With none, the script fails and changes
		// no file.
		want, into string
		// noDownload is a run that must download nothing; noGh, one that must
		// not call gh at all.
		noDownload, noGh bool
		says             []string
		never            []string
	}{
		{name: "S1", want: "0.2.0"},
		{name: "S2", given: withLocal("0.2.0"), want: "0.2.0", noGh: true, says: []string{"adp 0.2.0 is already installed"}},
		{name: "S2 with --dir", given: func(e *scriptEnv) {
			e.write(filepath.Join(e.repo, ".tools/bin/adp"), fakeAdp("0.2.0"), 0o755)
		}, args: []string{"--dir", ".tools/bin"}, want: "0.2.0", into: ".tools/bin", noGh: true, says: []string{"already installed"}},
		{name: "S2 in place but not on PATH", given: all(withLocal("0.2.0"), func(e *scriptEnv) { e.path = e.path[1:] }),
			want: "0.2.0", noGh: true, says: []string{"already installed", `export PATH="$HOME/.local/bin:$PATH"`}},
		{name: "S3", given: all(withLocal("0.2.0"), func(e *scriptEnv) {
			e.skill("adp-list", "0.3.0")
			e.skill("adp-spec", "0.3.0")
		}), want: "0.3.0"},
		{name: "S4", args: []string{"0.3.0"}, want: "0.3.0"},
		{name: "S4 a prerelease, by name", args: []string{"0.4.0-rc.1"}, want: "0.4.0-rc.1"},
		{name: "S5", given: noSkills, args: []string{"latest"}, want: "0.3.0"},
		{name: "S6", given: all(noSkills, func(e *scriptEnv) { e.remove(filepath.Join(e.gh, "latest")) }), args: []string{"latest"},
			noDownload: true, says: []string{"name a version"}},
		{name: "S7", given: noSkills, noGh: true, says: []string{"Name a version", "latest", "run this from a repository"}},
		{name: "S8", given: func(e *scriptEnv) { e.skill("adp-spec", "0.3.0") }, noGh: true,
			says: []string{"0.2.0", "0.3.0", "adp install"}},
		{name: "S9 a path", given: func(e *scriptEnv) { e.skill("adp-spec", "../x") }, noGh: true,
			says: []string{".agents/skills/adp-spec/SKILL.md"}, never: []string{"../x"}},
		{name: "S9 a command", given: func(e *scriptEnv) { e.skill("adp-spec", "0.2.0; id") }, noGh: true,
			says: []string{".agents/skills/adp-spec/SKILL.md"}, never: []string{"; id"}},
		{name: "S9 two lines", given: func(e *scriptEnv) { e.skill("adp-spec", "0.2.0\"\n  adp-version: \"0.3.0") }, noGh: true,
			says: []string{".agents/skills/adp-spec/SKILL.md"}},
		{name: "S9 a test build", given: func(e *scriptEnv) { e.skill("adp-spec", "0.0.0-dev+0123456789ab") }, noGh: true,
			says: []string{".agents/skills/adp-spec/SKILL.md"}},
		{name: "S9 no version", given: func(e *scriptEnv) { e.skill("adp-spec", "") }, noGh: true,
			says: []string{".agents/skills/adp-spec/SKILL.md"}},
		{name: "S9 a path as the argument", args: []string{"../x"}, noGh: true, says: []string{"isn't a release version"}, never: []string{"../x"}},
		{name: "S9 a command as the argument", args: []string{"0.2.0; id"}, noGh: true, says: []string{"isn't a release version"}},
		{name: "S9 two lines as the argument", args: []string{"0.2.0\n0.3.0"}, noGh: true, says: []string{"isn't a release version"}},
		{name: "S9 a leading v", args: []string{"v0.2.0"}, noGh: true, says: []string{"no leading v"}},
		{name: "S9 an empty argument", args: []string{""}, noGh: true, says: []string{"isn't a release version"}},
		{name: "S10", given: all(withLocal("0.2.0"), func(e *scriptEnv) {
			for _, p := range []string{"linux_amd64", "linux_arm64", "darwin_amd64", "darwin_arm64"} {
				e.write(filepath.Join(e.gh, "releases/v0.3.0/adp_0.3.0_"+p+".tar.gz"), []byte("altered"), 0o644)
			}
		}), args: []string{"0.3.0"}, says: []string{"doesn't match its checksum"}},
		{name: "S11", given: all(withLocal("0.2.0"), func(e *scriptEnv) {
			e.remove(filepath.Join(e.gh, "releases/v0.3.0/attested"))
		}), args: []string{"0.3.0"}, says: []string{"attestation", "no attestations found"}},
		{name: "S12 no gh", given: func(e *scriptEnv) { e.remove(filepath.Join(e.tools, "gh")) }, noGh: true,
			says: []string{"gh, the GitHub CLI, isn't installed", "https://cli.github.com"}},
		{name: "S12 an old gh", given: func(e *scriptEnv) { e.write(filepath.Join(e.gh, "old"), nil, 0o644) }, noDownload: true,
			says: []string{"too old", "Update gh"}},
		{name: "S12 no login", given: func(e *scriptEnv) { e.write(filepath.Join(e.gh, "logged-out"), nil, 0o644) }, noDownload: true,
			says: []string{"gh auth login", "GH_TOKEN"}},
		{name: "S13", given: func(e *scriptEnv) { e.path = e.path[1:] }, want: "0.2.0", says: []string{`export PATH="$HOME/.local/bin:$PATH"`}},
		{name: "S14", given: withOther, noGh: true, says: []string{otherTool + "/adp", "with the tool that put it there", "new shell or agent session"}},
		{name: "S15", given: withOther, args: []string{"--dir", ".tools/bin"}, want: "0.2.0", into: ".tools/bin",
			says: []string{otherTool + "/adp, comes first on PATH", "/.tools/bin:$PATH"}},
		{name: "S16 a platform", given: func(e *scriptEnv) { e.platform("FreeBSD", "riscv64", false) }, noGh: true, says: []string{"FreeBSD riscv64"}},
		{name: "S16 a version", args: []string{"9.9.9"}, says: []string{"9.9.9", "release not found"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newScriptEnv(t)
			if c.given != nil {
				c.given(e)
			}
			before := e.files(e.home, e.repo)
			out, ok := e.run(c.args...)
			if ok != (c.want != "") {
				t.Fatalf("exited 0: %v\n%s", ok, out)
			}
			dir := e.localBin
			if c.into != "" {
				dir = filepath.Join(e.repo, c.into)
			}
			after := e.files(e.home, e.repo)
			if c.want != "" {
				e.installed(filepath.Join(dir, "adp"), c.want)
				// Only the installed adp may differ: no profile, and no
				// temporary file.
				own := func(f string) bool { return strings.HasPrefix(f, filepath.Join(dir, "adp")+" ") }
				before, after = slices.DeleteFunc(before, own), slices.DeleteFunc(after, own)
			}
			if !slices.Equal(before, after) {
				t.Errorf("files changed.\nbefore: %q\nafter: %q", before, after)
			}
			for _, s := range c.says {
				if !strings.Contains(out, s) {
					t.Errorf("output lacks %q:\n%s", s, out)
				}
			}
			for _, s := range c.never {
				if strings.Contains(out, s) {
					t.Errorf("output has %q:\n%s", s, out)
				}
			}
			calls := e.calls()
			if c.noGh && calls != "" {
				t.Errorf("gh was called:\n%s", calls)
			}
			if c.noDownload && strings.Contains(calls, "release download") {
				t.Errorf("something was downloaded:\n%s", calls)
			}
		})
	}
}

// Each platform gets its own archive. An x64 shell on an Apple Silicon Mac
// gets arm64's.
func TestInstallScriptPlatforms(t *testing.T) {
	for _, c := range []struct {
		system, machine string
		translated      bool
		want            string
	}{
		{"Linux", "x86_64", false, "linux_amd64"},
		{"Linux", "aarch64", false, "linux_arm64"},
		{"Darwin", "x86_64", false, "darwin_amd64"},
		{"Darwin", "arm64", false, "darwin_arm64"},
		{"Darwin", "x86_64", true, "darwin_arm64"},
	} {
		t.Run(fmt.Sprintf("%s %s %v", c.system, c.machine, c.translated), func(t *testing.T) {
			e := newScriptEnv(t)
			e.platform(c.system, c.machine, c.translated)
			if out, ok := e.run(); !ok {
				t.Fatal(out)
			}
			data, err := os.ReadFile(filepath.Join(e.localBin, "adp"))
			if err != nil || !strings.Contains(string(data), c.want) {
				t.Errorf("installed %q, %v; want %s's", data, err, c.want)
			}
		})
	}
}

// Outside .adp/, as in the setup action's checkout, the script reads the
// skills in the current directory.
func TestInstallScriptOutsideRepository(t *testing.T) {
	e := newScriptEnv(t)
	data, err := os.ReadFile(e.script)
	if err != nil {
		t.Fatal(err)
	}
	e.remove(filepath.Dir(e.script))
	e.script = filepath.Join(e.home, "action", "install.sh")
	e.write(e.script, data, 0o755)
	if out, ok := e.run(); !ok {
		t.Fatal(out)
	}
	e.installed(filepath.Join(e.localBin, "adp"), "0.2.0")
}

// In .adp/, the script reads its own repository's skills, wherever it runs.
func TestInstallScriptFromAnotherDirectory(t *testing.T) {
	e := newScriptEnv(t)
	e.cwd = e.home
	if out, ok := e.run(); !ok {
		t.Fatal(out)
	}
	e.installed(filepath.Join(e.localBin, "adp"), "0.2.0")
}

// The script reads the version from the skills internal/bundle builds, so a
// change to their frontmatter can't break it unnoticed.
func TestInstallScriptReadsBuiltSkills(t *testing.T) {
	b, err := bundle.Build(adp.Source, "0.3.0")
	if err != nil {
		t.Fatal(err)
	}
	e := newScriptEnv(t)
	e.remove(filepath.Join(e.repo, ".agents"))
	if _, err := bundle.Install(e.repo, b, false); err != nil {
		t.Fatal(err)
	}
	if out, ok := e.run(); !ok {
		t.Fatal(out)
	}
	e.installed(filepath.Join(e.localBin, "adp"), "0.3.0")
}

// A script whose download was cut short, anywhere before its last line,
// runs nothing.
func TestInstallScriptCutShort(t *testing.T) {
	e := newScriptEnv(t)
	data, err := os.ReadFile(e.script)
	if err != nil {
		t.Fatal(err)
	}
	const last = "main \"$@\"\n"
	if !bytes.HasSuffix(data, []byte("\n"+last)) {
		t.Fatalf("install.sh doesn't end with %q", last)
	}
	lines := bytes.SplitAfter(data, []byte("\n"))
	before := e.files(e.home)
	for n := 1; n < len(lines)-2; n += 7 {
		e.write(e.script, bytes.Join(lines[:n], nil), 0o755)
		cmd := exec.Command(filepath.Join(e.tools, "sh"), e.script)
		cmd.Dir = e.repo
		cmd.Env = []string{"HOME=" + e.home, "PATH=" + strings.Join(e.path, ":"), "FAKE=" + e.gh}
		_ = cmd.Run() // a syntax error is expected
		if e.calls() != "" || !slices.Equal(before, e.files(e.home)) {
			t.Fatalf("the script's first %d lines ran something", n)
		}
	}
}

// Each release has the install script as a file of its own.
func TestReleaseHasInstallScript(t *testing.T) {
	data, err := os.ReadFile(".goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Release struct {
			ExtraFiles []struct {
				Glob string `yaml:"glob"`
			} `yaml:"extra_files"`
		} `yaml:"release"`
	}
	if err := yaml.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	for _, f := range config.Release.ExtraFiles {
		if f.Glob == "install.sh" {
			return
		}
	}
	t.Errorf(".goreleaser.yaml's release doesn't attach install.sh: %+v", config.Release.ExtraFiles)
}

// The release workflow builds nothing in a repository that install.sh's
// REPOSITORY line doesn't name, such as a fork that hasn't changed it.
func TestReleaseChecksRepositoryLine(t *testing.T) {
	const step = "Check the install script's repository"
	data, err := os.ReadFile(".github/workflows/adp-release.yml")
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Steps []struct {
				Name string `yaml:"name"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	// In the first job, which every other one waits for.
	var run string
	for _, s := range workflow.Jobs["tag"].Steps {
		if s.Name == step {
			run = s.Run
		}
	}
	if run == "" {
		t.Fatalf("adp-release.yml's tag job has no step %q", step)
	}
	for repository, want := range map[string]bool{scriptRepository(t): true, "someone/fork": false} {
		cmd := exec.Command("sh", "-e", "-c", run)
		cmd.Env = append(os.Environ(), "GITHUB_REPOSITORY="+repository)
		out, err := cmd.CombinedOutput()
		if (err == nil) != want {
			t.Errorf("in %s: %v, want passed %v:\n%s", repository, err, want, out)
		}
	}
}
