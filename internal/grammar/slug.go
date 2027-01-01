package grammar

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// slugMax is the longest slug, in characters (#54's spec §2.5, step 4).
const slugMax = 50

// Slug is a change folder's slug, worked out from an issue title by #54's
// spec §2.5's steps, except that apostrophes are dropped (#392): decompose
// (NFKD) and drop combining marks and apostrophes, straight or curly, so
// "ADP's" gives "adps", lowercase, turn each run of characters other than a–z
// and 0–9 into one hyphen and trim hyphens at either end, cut a result longer
// than 50 characters after the last whole word that fits, and give "change"
// when nothing is left.
func Slug(title string) string {
	var b strings.Builder
	hyphen := false
	for _, r := range norm.NFKD.String(title) {
		if unicode.Is(unicode.Mn, r) || r == '\'' || r == '’' {
			continue
		}
		r = unicode.ToLower(r)
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if hyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			hyphen = false
			b.WriteRune(r)
			continue
		}
		hyphen = true
	}
	s := b.String() // ASCII from here, so bytes are characters
	if len(s) > slugMax {
		if i := strings.LastIndexByte(s[:slugMax+1], '-'); i > 0 {
			s = s[:i]
		} else {
			s = s[:slugMax]
		}
	}
	if s == "" {
		return "change"
	}
	return s
}
