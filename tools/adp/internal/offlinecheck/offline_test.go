// Package offlinecheck is temporary: it shows L2 of #51's spec once, in
// #162's PR, and is removed before merging. A local-tier test that reaches
// GitHub must fail in adp-test.yml, which runs with no network.
package offlinecheck

import (
	"net/http"
	"testing"
	"time"
)

func TestReachesGitHub(t *testing.T) {
	c := http.Client{Timeout: 10 * time.Second}
	resp, err := c.Get("https://api.github.com/zen")
	if err != nil {
		t.Fatalf("reaching GitHub: %v", err)
	}
	resp.Body.Close()
}
