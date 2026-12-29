package adp_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"
)

// #321: each adp-check workflow in examples/ci/ has the triggers and the job
// condition of the contract suite's stub, which the suite tests on GitHub,
// with and without a merge queue.
func TestExampleWorkflowsMatchStub(t *testing.T) {
	type workflow struct {
		On   map[string]any `yaml:"on"`
		Jobs map[string]struct {
			If string `yaml:"if"`
		} `yaml:"jobs"`
	}
	read := func(path string) workflow {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var wf workflow
		if err := yaml.Unmarshal(data, &wf); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return wf
	}
	stub := read("internal/remote/assets/.github/workflows/adp-check.yml")
	paths, err := filepath.Glob("examples/ci/*/*.yml")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no workflows in examples/ci/ (%v)", err)
	}
	for _, path := range paths {
		if got := read(path); !reflect.DeepEqual(got, stub) {
			t.Errorf("%s has triggers and jobs %+v, want the stub's, %+v", path, got, stub)
		}
	}
}
