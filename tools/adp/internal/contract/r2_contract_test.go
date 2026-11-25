//go:build contract

package contract

import "testing"

// TEMPORARY, for #158's PR only: a test that always fails, to show a remote
// run posts a test failure and still deletes its repository (#51's spec,
// R2). Removed before the PR merges.
func TestTemporaryFailureForR2(t *testing.T) {
	t.Fatal("this test fails on purpose, to show R2")
}
