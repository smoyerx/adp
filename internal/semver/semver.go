// Package semver parses semantic versions (https://semver.org, 2.0.0) and
// compares them by precedence, prereleases included. ADP's versions are
// bare, with no leading v (#3's spec §2.1).
package semver

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a parsed semantic version. Build metadata is dropped: it has
// no part in precedence.
type Version struct {
	major, minor, patch uint64
	pre                 []string // dot-separated prerelease identifiers
}

// Parse parses s, a bare semantic version such as 0.1.0-rc.1 or
// 0.0.0-dev+0123456789ab.dirty.
func Parse(s string) (Version, error) {
	bad := func(why string) (Version, error) {
		return Version{}, fmt.Errorf("%q isn't a semantic version: %s", s, why)
	}
	rest := s
	if i := strings.IndexByte(rest, '+'); i >= 0 {
		if !identifiers(rest[i+1:], false) {
			return bad("bad build metadata")
		}
		rest = rest[:i]
	}
	var v Version
	if i := strings.IndexByte(rest, '-'); i >= 0 {
		if !identifiers(rest[i+1:], true) {
			return bad("bad prerelease")
		}
		v.pre = strings.Split(rest[i+1:], ".")
		rest = rest[:i]
	}
	core := strings.Split(rest, ".")
	if len(core) != 3 {
		return bad("want MAJOR.MINOR.PATCH")
	}
	for i, p := range []*uint64{&v.major, &v.minor, &v.patch} {
		n, ok := number(core[i])
		if !ok {
			return bad("bad number " + strconv.Quote(core[i]))
		}
		*p = n
	}
	return v, nil
}

// Compare returns -1, 0 or 1 as a has lower, equal or higher precedence
// than b.
func Compare(a, b Version) int {
	for _, c := range [][2]uint64{{a.major, b.major}, {a.minor, b.minor}, {a.patch, b.patch}} {
		if c[0] != c[1] {
			return cmp(c[0] < c[1])
		}
	}
	switch {
	case len(a.pre) == 0 && len(b.pre) == 0:
		return 0
	case len(a.pre) == 0:
		return 1 // a release is higher than its prereleases
	case len(b.pre) == 0:
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		x, y := a.pre[i], b.pre[i]
		if x == y {
			continue
		}
		nx, xNum := number(x)
		ny, yNum := number(y)
		switch {
		case xNum && yNum:
			return cmp(nx < ny)
		case xNum:
			return -1 // numeric identifiers are lower than alphanumeric ones
		case yNum:
			return 1
		default:
			return cmp(x < y)
		}
	}
	if len(a.pre) == len(b.pre) {
		return 0
	}
	return cmp(len(a.pre) < len(b.pre))
}

func cmp(less bool) int {
	if less {
		return -1
	}
	return 1
}

// number parses a numeric identifier: digits, with no leading zero.
func number(s string) (uint64, bool) {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil
}

// identifiers reports whether s is non-empty dot-separated identifiers of
// [0-9A-Za-z-]; for a prerelease, numeric ones have no leading zero.
func identifiers(s string, pre bool) bool {
	for _, id := range strings.Split(s, ".") {
		if id == "" {
			return false
		}
		numeric := true
		for _, r := range id {
			switch {
			case r >= '0' && r <= '9':
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '-':
				numeric = false
			default:
				return false
			}
		}
		if pre && numeric && len(id) > 1 && id[0] == '0' {
			return false
		}
	}
	return true
}
