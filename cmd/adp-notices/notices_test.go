package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const root = "../.."

// The committed THIRD_PARTY_NOTICES is the one for the modules compiled in,
// so a dependency can't be added or upgraded without it.
func TestNoticesCurrent(t *testing.T) {
	want, err := generate(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, noticesFile))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is out of date: run go run ./cmd/adp-notices in the repository root, and commit it", noticesFile)
	}
}

// Every release archive holds ADP's license and the third-party notices.
func TestArchivesHoldNotices(t *testing.T) {
	config, err := readConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Archives) == 0 {
		t.Fatal(".goreleaser.yaml has no archives")
	}
	for i, a := range config.Archives {
		for _, f := range []string{"LICENSE", noticesFile} {
			if !slices.Contains(a.Files, f) {
				t.Errorf(".goreleaser.yaml's archive %d doesn't list %s", i, f)
			}
			if _, err := os.Stat(filepath.Join(root, f)); err != nil {
				t.Error(err)
			}
		}
	}
}

func TestWriteNotices(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := component{name: "example.com/m v1.0.0", root: dir, dirs: map[string]bool{dir: true}}

	write("NOTICE", "A notice.\n")
	write("license.go", "package m\n")
	if err := writeNotices(&bytes.Buffer{}, c); err == nil || !strings.Contains(err.Error(), c.name) {
		t.Errorf("no license file: error %v, want one naming %s", err, c.name)
	}

	write("LICENSE-MIT.txt", "The terms.\r\n")
	write("sub/COPYING", "The sub terms.\n")
	c.dirs[filepath.Join(dir, "sub")] = true
	var out bytes.Buffer
	if err := writeNotices(&out, c); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\nexample.com/m v1.0.0\n",
		"\n--- LICENSE-MIT.txt ---\n\nThe terms.\n",
		"\n--- NOTICE ---\n\nA notice.\n",
		"\n--- sub/COPYING ---\n\nThe sub terms.\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, &out)
		}
	}
	if strings.Contains(out.String(), "package m") {
		t.Error("output holds a Go source file")
	}
}
