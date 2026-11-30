package semver

import "testing"

// V3: versions compare by semantic-version precedence, prereleases
// included, and build metadata is ignored (#3's spec §2.1, row V3).
func TestV3Precedence(t *testing.T) {
	// Each version is lower than the next.
	ordered := []string{
		"0.0.0-dev",
		"0.1.0-alpha",
		"0.1.0-alpha.1",
		"0.1.0-alpha.beta",
		"0.1.0-rc.1",
		"0.1.0-rc.2",
		"0.1.0-rc.10",
		"0.1.0",
		"0.1.1",
		"0.2.0",
		"0.10.0",
		"1.0.0",
	}
	for i, a := range ordered {
		for j, b := range ordered {
			want := 0
			switch {
			case i < j:
				want = -1
			case i > j:
				want = 1
			}
			if got := mustCompare(t, a, b); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", a, b, got, want)
			}
		}
	}
}

func TestBuildMetadataIgnored(t *testing.T) {
	for _, c := range []struct{ a, b string }{
		{"0.0.0-dev+0123456789ab", "0.0.0-dev"},
		{"0.0.0-dev+0123456789ab.dirty", "0.0.0-dev+ba9876543210"},
		{"1.2.3+build.5", "1.2.3"},
	} {
		if got := mustCompare(t, c.a, c.b); got != 0 {
			t.Errorf("Compare(%s, %s) = %d, want 0", c.a, c.b, got)
		}
	}
	if got := mustCompare(t, "0.0.0-dev+0123456789ab", "0.1.0-rc.1"); got != -1 {
		t.Errorf("a derived version doesn't sort below every release: %d", got)
	}
}

func TestParseRejects(t *testing.T) {
	for _, s := range []string{
		"", "v0.1.0", "0.1", "0.1.0.0", "01.1.0", "0.01.0", "0.1.01",
		"0.1.0-", "0.1.0-rc..1", "0.1.0-rc.01", "0.1.0+", "0.1.0+a..b",
		"0.1.0-rc_1", " 0.1.0", "0.1.0 ", "(devel)",
	} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) succeeded, want an error", s)
		}
	}
}

func TestParseAccepts(t *testing.T) {
	for _, s := range []string{"0.0.0", "0.1.0-rc.1", "0.0.0-dev+0123456789ab.dirty", "1.0.0-0A-b.1+x-y.0"} {
		if _, err := Parse(s); err != nil {
			t.Errorf("Parse(%q): %v", s, err)
		}
	}
}

func mustCompare(t *testing.T, a, b string) int {
	t.Helper()
	va, err := Parse(a)
	if err != nil {
		t.Fatalf("Parse(%q): %v", a, err)
	}
	vb, err := Parse(b)
	if err != nil {
		t.Fatalf("Parse(%q): %v", b, err)
	}
	return Compare(va, vb)
}
