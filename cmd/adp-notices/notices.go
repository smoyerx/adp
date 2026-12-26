package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const header = `Third-party notices for adp

The adp binary includes the Go standard library and the Go modules below. Each
is under its own license, given here in full. ADP itself is under the license
in the file LICENSE.
`

// releaseConfig is what adp-notices reads of .goreleaser.yaml.
type releaseConfig struct {
	Builds []struct {
		Main   string   `yaml:"main"`
		Env    []string `yaml:"env"`
		Goos   []string `yaml:"goos"`
		Goarch []string `yaml:"goarch"`
	} `yaml:"builds"`
	Archives []struct {
		Files []string `yaml:"files"`
	} `yaml:"archives"`
}

func readConfig(root string) (releaseConfig, error) {
	var c releaseConfig
	data, err := os.ReadFile(filepath.Join(root, ".goreleaser.yaml"))
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf(".goreleaser.yaml: %w", err)
	}
	return c, nil
}

// component is one module, or Go itself, with the directories that may hold
// its notices: its root, and each directory from there to a package compiled
// in.
type component struct {
	name string // such as "github.com/spf13/cobra v1.10.2"
	root string
	dirs map[string]bool
}

// generate gives THIRD_PARTY_NOTICES for the repository at root: the notices
// of every module compiled into any platform's release build, from
// .goreleaser.yaml, after Go's own.
func generate(root string) ([]byte, error) {
	config, err := readConfig(root)
	if err != nil {
		return nil, err
	}
	goroot, err := goOut(root, nil, "env", "GOROOT")
	if err != nil {
		return nil, err
	}
	goroot = strings.TrimSpace(goroot)
	// No version for Go: a developer's toolchain may be newer than go.mod's.
	std := component{name: "Go standard library", root: goroot, dirs: map[string]bool{goroot: true}}

	modules := map[string]component{}
	for _, b := range config.Builds {
		for _, goos := range b.Goos {
			for _, goarch := range b.Goarch {
				env := append(slices.Clone(b.Env), "GOOS="+goos, "GOARCH="+goarch)
				if err := addModules(modules, root, env, b.Main); err != nil {
					return nil, err
				}
			}
		}
	}
	if len(modules) == 0 {
		return nil, errors.New(".goreleaser.yaml's builds compile in no module")
	}
	var names []string
	for name := range modules {
		names = append(names, name)
	}
	slices.Sort(names)

	var out bytes.Buffer
	out.WriteString(header)
	if err := writeNotices(&out, std); err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := writeNotices(&out, modules[name]); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}

// addModules adds to modules each module other than the main one that a
// build of pkg with env compiles in.
func addModules(modules map[string]component, root string, env []string, pkg string) error {
	const format = "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}\t{{$.Dir}}{{end}}{{end}}"
	list, err := goOut(root, env, "list", "-deps", "-f", format, pkg)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(list, "\n") {
		f := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if len(f) != 3 {
			continue // a standard library or main module package
		}
		c, ok := modules[f[0]]
		if !ok {
			c = component{name: f[0], root: f[1], dirs: map[string]bool{f[1]: true}}
			modules[f[0]] = c
		}
		for d := f[2]; len(d) > len(c.root); d = filepath.Dir(d) {
			c.dirs[d] = true
		}
	}
	return nil
}

// noticeName matches a file that holds a license or a notice, such as
// LICENSE, LICENSE-APACHE.txt, NOTICE or PATENTS.
var noticeName = regexp.MustCompile(`(?i)^(licen[sc]e|copying|copyright|notice|patents)([-._].*)?$`)

// writeNotices writes c's heading, then each of its notice files in full. A
// component with no license file is an error: someone must find its terms.
func writeNotices(out *bytes.Buffer, c component) error {
	var dirs []string
	for d := range c.dirs {
		dirs = append(dirs, d)
	}
	slices.Sort(dirs)
	fmt.Fprintf(out, "\n%s\n%s\n%[1]s\n", strings.Repeat("=", 78), c.name)
	licensed := false
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() || !noticeName.MatchString(e.Name()) || strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			p := filepath.Join(d, e.Name())
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(c.root, p)
			if err != nil {
				return err
			}
			if l := strings.ToLower(e.Name()); strings.HasPrefix(l, "licen") || strings.HasPrefix(l, "copying") {
				licensed = true
			}
			text := strings.Trim(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
			fmt.Fprintf(out, "\n--- %s ---\n\n%s\n", filepath.ToSlash(rel), text)
		}
	}
	if !licensed {
		return fmt.Errorf("%s has no license file in %s: find its license before releasing it", c.name, c.root)
	}
	return nil
}

// goOut runs the go command in dir, with env added to the environment.
func goOut(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go %s: %v: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
