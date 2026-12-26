package remote

import (
	"testing"
	"time"
)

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

var now = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

func marked(name string, age time.Duration) Repo {
	return Repo{Name: name, Topics: []string{Topic}, CreatedAt: now.Add(-age)}
}

// R3's selection and R4: the sweep selects only marked repositories past
// the age limit.
func TestSweepSelect(t *testing.T) {
	tests := []struct {
		name string
		repo Repo
		want bool
	}{
		{"R3: marked, past the age limit", marked("adp-run-1-1", 7*time.Hour), true},
		{"R4: marked, younger than the age limit", marked("adp-run-2-1", time.Hour), false},
		{"marked, exactly at the age limit", marked("adp-run-3-1", AgeLimit), false},
		{"R4: unmarked, old", Repo{Name: "my-project", CreatedAt: now.Add(-1000 * time.Hour)}, false},
		{"R4: the topic without the name, old", Repo{Name: "adp-runner", Topics: []string{Topic}, CreatedAt: now.Add(-1000 * time.Hour)}, false},
		{"R4: the name without the topic, old", Repo{Name: "adp-run-4-1", CreatedAt: now.Add(-1000 * time.Hour)}, false},
	}
	for _, tt := range tests {
		if got := SweepSelect(tt.repo, now); got != tt.want {
			t.Errorf("%s: SweepSelect = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// R7: the cap counts marked repositories younger than the age limit.
func TestCapReached(t *testing.T) {
	young := func(n string) Repo { return marked(n, time.Hour) }
	tests := []struct {
		name  string
		repos []Repo
		want  bool
	}{
		{"none", nil, false},
		{"two runs in progress", []Repo{young("adp-run-1-1"), young("adp-run-2-1")}, false},
		{"three runs in progress", []Repo{young("adp-run-1-1"), young("adp-run-2-1"), young("adp-run-3-1")}, true},
		{"two in progress, and a leftover past the age limit", []Repo{young("adp-run-1-1"), young("adp-run-2-1"), marked("adp-run-3-1", 7*time.Hour)}, false},
		{"two in progress, and unmarked repositories", []Repo{young("adp-run-1-1"), young("adp-run-2-1"),
			{Name: "adp-runner", CreatedAt: now}, {Name: "adp-run-9-1", CreatedAt: now}}, false},
	}
	for _, tt := range tests {
		if got := CapReached(tt.repos, now); got != tt.want {
			t.Errorf("%s: CapReached = %v, want %v", tt.name, got, tt.want)
		}
	}
}
