// Package remote is the remote tier's logic (#51's design, adp-remote): the
// decisions a remote run makes, as functions tested in the local tier, and
// the run itself, which cmd/adp-remote starts in the runner repository.
package remote

import (
	"regexp"
	"slices"
	"time"
)

// Topic is the topic every throwaway repository carries, half of its mark.
const Topic = "adp-throwaway"

// Repo is what the mark and the sweep read of a repository.
type Repo struct {
	Name      string
	Topics    []string
	CreatedAt time.Time
}

var markedName = regexp.MustCompile(`^adp-run-[0-9]+-[0-9]+$`)

// RepoName is a run's throwaway repository name, from its Actions run id
// and attempt.
func RepoName(runID, attempt string) string {
	return "adp-run-" + runID + "-" + attempt
}

// Marked reports whether the tier made repo: its name is a run's and it
// carries Topic. Nothing in adp-remote deletes a repository that isn't.
func Marked(repo Repo) bool {
	return markedName.MatchString(repo.Name) && slices.Contains(repo.Topics, Topic)
}

// AgeLimit is how long a throwaway repository may live before the sweep
// deletes it. A run never outlasts its job's 120-minute timeout, so the sweep
// never deletes a running run's repository.
const AgeLimit = 6 * time.Hour

// MaxRuns is the cap on remote runs in progress at once (#51's spec §2.9).
const MaxRuns = 3

// SweepSelect reports whether the sweep deletes repo: it carries the mark,
// and was created more than AgeLimit before now (R3, R4).
func SweepSelect(repo Repo, now time.Time) bool {
	return Marked(repo) && now.Sub(repo.CreatedAt) > AgeLimit
}

// CapReached reports whether MaxRuns runs are in progress: that many marked
// repositories younger than AgeLimit (R7). A marked repository past it is a
// leftover, which the sweep deletes, so it doesn't count.
func CapReached(repos []Repo, now time.Time) bool {
	n := 0
	for _, r := range repos {
		if Marked(r) && now.Sub(r.CreatedAt) <= AgeLimit {
			n++
		}
	}
	return n >= MaxRuns
}
