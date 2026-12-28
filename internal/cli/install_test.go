package cli

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/bundle"
)

// #3's spec §3.2 and V1, through the CLI with the real embedded bundle.
// internal/bundle's tests run rows I1–I7 against fixture sources at chosen
// versions; these check the command around them. Each run gets a fresh
// repository directory at the same path, <tmp>/repo, so a row's text and
// JSON runs, and V1's run with --skill-version, start alike.

type installWant struct {
	setup  func(t *testing.T, repo string) // prepares the fresh repository
	inRepo bool                            // run with the repository as the working directory, giving no <dir>
	text   []string                        // substrings of stdout, or of stderr for an error
	result func(repo string) string        // the JSON result, or nil for an error
	code   string                          // the error code, for an error
	errMsg string                          // a substring of the error message
	after  func(t *testing.T, repo string) // checks the repository after each run
}

// noSource makes every read from GitHub or git fail, so a row shows that
// adp install reads neither.
func noSource(f *fake) {
	f.errs = map[string]error{"RequireClone": errors.New("adp install read git"), "Repo": errors.New("adp install read GitHub")}
}

func installRow(id string, args []string, w installWant) row {
	return row{id: id, given: noSource, args: append([]string{"install"}, args...), install: &w}
}

// realSkills is the embedded bundle's skill names.
func realSkills(t *testing.T) []string {
	t.Helper()
	b, err := bundle.Build(adp.Source, adp.Version())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range b.Skills {
		out = append(out, s.Name)
	}
	return out
}

func quoted(names []string) string {
	out := []string{}
	for _, n := range names {
		out = append(out, `"`+n+`"`)
	}
	return "[" + strings.Join(out, ",") + "]"
}

// skillVersionFlag is a --skill-version given a version, not a placeholder
// such as <v>.
var skillVersionFlag = regexp.MustCompile(`--skill-version ([0-9][^\s` + "`" + `]*)`)

// installedSkills checks that every real skill is in .agents/skills/, at
// adp.Version(): V1's installed skills, each with metadata.adp-version and
// every --skill-version at the running version.
func installedSkills(t *testing.T, repo string) {
	t.Helper()
	for _, name := range realSkills(t) {
		dir := filepath.Join(repo, ".agents", "skills", name)
		data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		fm, _, err := bundle.Frontmatter(data)
		if err != nil {
			t.Fatal(err)
		}
		if meta, _ := fm["metadata"].(map[string]any); meta["adp-version"] != adp.Version() {
			t.Errorf("%s: metadata.adp-version = %v, want %s", name, meta["adp-version"], adp.Version())
		}
		err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(p)
			if strings.Contains(string(data), "{{adp-version}}") {
				t.Errorf("%s isn't stamped", p)
			}
			for _, m := range skillVersionFlag.FindAllStringSubmatch(string(data), -1) {
				if m[1] != adp.Version() {
					t.Errorf("%s: --skill-version %s, want %s", p, m[1], adp.Version())
				}
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// releaseScript checks that .adp/install.sh is executable and the same as
// install.sh at this repository's root, which each release attaches.
func releaseScript(t *testing.T, repo string) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join(sourceRoot, "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(repo, ".adp", "install.sh")
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("%s isn't the release's install.sh", p)
	}
	if fi, err := os.Stat(p); err != nil || fi.Mode() != 0o755 {
		t.Errorf("%s: %v, %v; want mode 0755", p, fi.Mode(), err)
	}
}

// sourceRoot is this repository's root, absolute, since a row may change the
// working directory.
var sourceRoot = func() string {
	dir, err := filepath.Abs("../..")
	if err != nil {
		panic(err)
	}
	return dir
}()

func linked(t *testing.T, repo string) {
	t.Helper()
	for _, name := range realSkills(t) {
		got, err := os.Readlink(filepath.Join(repo, ".claude", "skills", name))
		if err != nil || got != "../../.agents/skills/"+name {
			t.Errorf("%s: link %q, %v", name, got, err)
		}
	}
}

func notLinked(t *testing.T, repo string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(repo, ".claude")); !os.IsNotExist(err) {
		t.Errorf(".claude exists: %v", err)
	}
}

func writeFile(t *testing.T, p, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

const newerSkill = "---\nname: adp-list\ndescription: x\nmetadata:\n  adp-version: \"99.0.0\"\n---\nnewer\n"

var installRows = []row{
	installRow("I1/cli", []string{"REPO"}, installWant{
		text: []string{"wrote .agents/skills/adp-list", "wrote .adp/install.sh", "links: none"},
		result: func(repo string) string {
			return `{"dir":"` + repo + `","skills":SKILLS,"removed":[],"links":false,"script":".adp/install.sh"}`
		},
		after: func(t *testing.T, repo string) {
			installedSkills(t, repo)
			releaseScript(t, repo) // #288's W1
			notLinked(t, repo)
		},
	}),
	installRow("W2/cli", []string{"REPO"}, installWant{
		setup: func(t *testing.T, repo string) {
			writeFile(t, filepath.Join(repo, ".adp/install.sh"), "edited\n")
			writeFile(t, filepath.Join(repo, ".adp/other.yml"), "keep\n")
		},
		result: func(repo string) string {
			return `{"dir":"` + repo + `","skills":SKILLS,"removed":[],"links":false,"script":".adp/install.sh"}`
		},
		after: func(t *testing.T, repo string) {
			releaseScript(t, repo)
			if got, err := os.ReadFile(filepath.Join(repo, ".adp/other.yml")); string(got) != "keep\n" {
				t.Errorf("other.yml changed: %q, %v", got, err)
			}
		},
	}),
	installRow("I1/cwd", nil, installWant{
		inRepo: true,
		result: func(repo string) string {
			return `{"dir":"` + repo + `","skills":SKILLS,"removed":[],"links":false,"script":".adp/install.sh"}`
		},
		after: installedSkills,
	}),
	installRow("I2/cli", []string{"REPO", "--claude"}, installWant{
		setup: func(t *testing.T, repo string) {
			writeFile(t, filepath.Join(repo, ".claude/skills/other/SKILL.md"), "keep\n")
		},
		text: []string{"links: .claude/skills/"},
		result: func(repo string) string {
			return `{"dir":"` + repo + `","skills":SKILLS,"removed":[],"links":true,"script":".adp/install.sh"}`
		},
		after: func(t *testing.T, repo string) {
			installedSkills(t, repo)
			linked(t, repo)
			if got, err := os.ReadFile(filepath.Join(repo, ".claude/skills/other/SKILL.md")); string(got) != "keep\n" {
				t.Errorf("other changed: %q, %v", got, err)
			}
		},
	}),
	installRow("I3/cli", []string{"REPO"}, installWant{
		setup: func(t *testing.T, repo string) {
			writeFile(t, filepath.Join(repo, ".agents/skills/adp-gone/SKILL.md"), "---\nmetadata:\n  adp-version: \"0.0.0-dev\"\n---\n")
			if err := os.MkdirAll(filepath.Join(repo, ".claude/skills"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../../.agents/skills/adp-gone", filepath.Join(repo, ".claude/skills/adp-gone")); err != nil {
				t.Fatal(err)
			}
		},
		text: []string{"removed .agents/skills/adp-gone"},
		result: func(repo string) string {
			return `{"dir":"` + repo + `","skills":SKILLS,"removed":["adp-gone"],"links":true,"script":".adp/install.sh"}`
		},
		after: func(t *testing.T, repo string) {
			linked(t, repo)
			if _, err := os.Lstat(filepath.Join(repo, ".claude/skills/adp-gone")); !os.IsNotExist(err) {
				t.Errorf("adp-gone's link is still there: %v", err)
			}
		},
	}),
	installRow("I4/cli", []string{"REPO", "--claude"}, installWant{
		setup: func(t *testing.T, repo string) {
			writeFile(t, filepath.Join(repo, ".agents/skills/adp-list/SKILL.md"), newerSkill)
			writeFile(t, filepath.Join(repo, ".adp/install.sh"), "newer\n")
		},
		code:   "install-downgrade",
		errMsg: "the installed skills are version 99.0.0, newer than this adp's " + adp.Version(),
		after: func(t *testing.T, repo string) {
			if got, _ := os.ReadFile(filepath.Join(repo, ".agents/skills/adp-list/SKILL.md")); string(got) != newerSkill {
				t.Errorf("adp-list changed:\n%s", got)
			}
			// #288's W3.
			if got, _ := os.ReadFile(filepath.Join(repo, ".adp/install.sh")); string(got) != "newer\n" {
				t.Errorf("install.sh changed:\n%s", got)
			}
			entries, _ := os.ReadDir(filepath.Join(repo, ".agents/skills"))
			if len(entries) != 1 {
				t.Errorf(".agents/skills holds %d entries, want 1", len(entries))
			}
			notLinked(t, repo)
		},
	}),
	installRow("I/two-dirs", []string{"a", "b"}, installWant{errMsg: "adp install takes at most one directory"}),
	installRow("I/not-a-dir", []string{"REPO/file"}, installWant{
		setup:  func(t *testing.T, repo string) { writeFile(t, filepath.Join(repo, "file"), "x\n") },
		errMsg: "isn't a directory",
	}),
	installRow("I/missing-dir", []string{"REPO/none"}, installWant{errMsg: "isn't a directory"}),
}

// installRoot is the directory the install rows' repositories are made in,
// one per row, each removed when its run ends.
var installRoot = sync.OnceValue(func() string {
	dir, err := os.MkdirTemp("", "adp-install-rows-")
	if err != nil {
		panic(err)
	}
	return dir
})

// inDir runs fn with repo as the working directory when in is set, and
// restores it before returning, since later rows read testdata/.
func inDir(t *testing.T, in bool, repo string, fn func() Result) Result {
	t.Helper()
	if !in {
		return fn()
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(wd); err != nil {
			t.Fatal(err)
		}
	}()
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	return fn()
}

// runInstallRow runs an install row as text and as JSON, each on a fresh
// repository, and checks its output and the repository.
func runInstallRow(t *testing.T, ref refDoc, r row, f *fake, seen map[string]bool) {
	t.Helper()
	w := r.install
	// The same path in every run of the row, so V1's run prints the same.
	root := filepath.Join(installRoot(), strings.ReplaceAll(r.id, "/", "_"))
	t.Cleanup(func() { os.RemoveAll(root) })
	repo := filepath.Join(root, "repo")
	fresh := func() []string {
		if err := os.RemoveAll(repo); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		if w.setup != nil {
			w.setup(t, repo)
		}
		args := []string{}
		for _, a := range r.args {
			args = append(args, strings.Replace(a, "REPO", repo, 1))
		}
		return args
	}
	errRow := w.result == nil

	args := fresh()
	res := inDir(t, w.inRepo, repo, func() Result { return run(args, nil, nil, f) })
	if errRow {
		if res.Code != 1 || res.Stdout != "" || !strings.Contains(res.Stderr, w.errMsg) {
			t.Errorf("want exit 1, no stdout and %q on stderr; got exit %d, stdout %q, stderr %q", w.errMsg, res.Code, res.Stdout, res.Stderr)
		}
	} else if res.Code != 0 || res.Stderr != "" {
		t.Fatalf("exit %d, stderr %q", res.Code, res.Stderr)
	}
	for _, s := range w.text {
		if !strings.Contains(res.Stdout+res.Stderr, s) {
			t.Errorf("output lacks %q:\n%s%s", s, res.Stdout, res.Stderr)
		}
	}
	if w.after != nil {
		w.after(t, repo)
	}

	args = append(fresh(), "--json")
	res = inDir(t, w.inRepo, repo, func() Result { return run(args, nil, nil, f) })
	var doc map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("--json stdout isn't one JSON document: %v\n%s", err, res.Stdout)
	}
	if doc["command"] != "install" {
		t.Errorf("command = %v, want install", doc["command"])
	}
	if errRow {
		e, _ := doc["error"].(map[string]any)
		msg, _ := e["message"].(string)
		code, _ := e["code"].(string)
		if res.Code != 1 || doc["result"] != nil || !strings.Contains(msg, w.errMsg) || code != w.code {
			t.Errorf("want exit 1 and an error document with code %q and %q; got exit %d, %s", w.code, w.errMsg, res.Code, res.Stdout)
		}
	} else {
		var want any
		if err := json.Unmarshal([]byte(strings.Replace(w.result(repo), "SKILLS", quoted(realSkills(t)), 1)), &want); err != nil {
			t.Fatal(err)
		}
		if res.Code != 0 || !reflect.DeepEqual(doc["result"], want) {
			t.Errorf("exit %d, result %v, want exit 0, result %v", res.Code, doc["result"], want)
		}
	}
	if w.after != nil {
		w.after(t, repo)
	}
	ref.check(t, doc, seen)
}

// The install rows list the real bundle's skills, in order.
func TestRealSkillsSorted(t *testing.T) {
	if names := realSkills(t); !slices.IsSorted(names) || len(names) == 0 {
		t.Errorf("skills %v", names)
	}
}
