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
