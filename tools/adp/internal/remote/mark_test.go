package remote

import "testing"

func TestRepoName(t *testing.T) {
	if got := RepoName("123456", "2"); got != "adp-run-123456-2" {
		t.Errorf("RepoName = %q", got)
	}
}

func TestMarked(t *testing.T) {
	tests := []struct {
		name string
		repo Repo
		want bool
	}{
		{"name and topic", Repo{Name: "adp-run-123-1", Topics: []string{"go", Topic}}, true},
		{"topic only", Repo{Name: "my-project", Topics: []string{Topic}}, false},
		{"name only", Repo{Name: "adp-run-123-1"}, false},
		{"name with a suffix", Repo{Name: "adp-run-123-1-keep", Topics: []string{Topic}}, false},
		{"name without an attempt", Repo{Name: "adp-run-123", Topics: []string{Topic}}, false},
		{"another prefix", Repo{Name: "xadp-run-123-1", Topics: []string{Topic}}, false},
		{"the runner repository", Repo{Name: "adp-runner", Topics: []string{Topic}}, false},
	}
	for _, tt := range tests {
		if got := Marked(tt.repo); got != tt.want {
			t.Errorf("%s: Marked(%+v) = %v, want %v", tt.name, tt.repo, got, tt.want)
		}
	}
}
