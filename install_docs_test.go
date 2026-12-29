package adp_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// #321: each adp-check workflow in docs/install.md works with a merge queue
// too. It runs on merge_group, where its job is skipped, which GitHub counts
// as a pass. The contract suite tests that against GitHub with its stub.
func TestDocsWorkflowsHandleMergeQueue(t *testing.T) {
	data, err := os.ReadFile("docs/install.md")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, m := range regexp.MustCompile("(?s)```yaml\n(.*?)```").FindAllStringSubmatch(string(data), -1) {
		if !strings.HasPrefix(m[1], "name: adp-check\n") {
			continue
		}
		n++
		var wf struct {
			On   map[string]struct{ Types []string } `yaml:"on"`
			Jobs map[string]struct{ If string }      `yaml:"jobs"`
		}
		if err := yaml.Unmarshal([]byte(m[1]), &wf); err != nil {
			t.Fatalf("workflow %d: %v", n, err)
		}
		if want := []string{"opened", "edited", "synchronize", "reopened"}; !slices.Equal(wf.On["pull_request"].Types, want) {
			t.Errorf("workflow %d runs on pull_request %v, want %v", n, wf.On["pull_request"].Types, want)
		}
		if _, ok := wf.On["merge_group"]; !ok {
			t.Errorf("workflow %d doesn't run on merge_group", n)
		}
		if got, want := wf.Jobs["adp-check"].If, "github.event_name == 'pull_request'"; got != want {
			t.Errorf("workflow %d's job has the condition %q, want %q", n, got, want)
		}
	}
	if n != 2 {
		t.Errorf("docs/install.md has %d adp-check workflows, want 2: with the setup action and with mise", n)
	}
}
