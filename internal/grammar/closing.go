package grammar

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Phrase is one closing-keyword phrase: its text, from the keyword to the
// end of the issue reference, and the line, from 1, its keyword is on.
type Phrase struct {
	Text string
	Line int
}

// closingKeywords are the keywords of #32's spec §2.6, longest first among
// those that share a stem, so "closes" is tried before "close".
var closingKeywords = []string{
	"closing", "closes", "closed", "close",
	"fixing", "fixes", "fixed", "fix",
	"resolving", "resolves", "resolved", "resolve",
}

// issueRefRe matches an issue reference at the start of a string: #N,
// owner/repo#N, or a URL whose path is /<owner>/<repo>/issues/<N>.
var issueRefRe = regexp.MustCompile(`^(?:#[0-9]+|[A-Za-z0-9-]+/[A-Za-z0-9._-]+#[0-9]+|https?://[^/\s]+/[^/\s]+/[^/\s]+/issues/[0-9]+)`)

// wordRune reports whether r joins a keyword into a longer word.
func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

// ClosingPhrases returns every closing-keyword phrase in text, in order
// (#32's spec §2.6). The text is read as plain text, with no regard to
// Markdown: a keyword, as a whole word and in any case; an optional colon;
// a run of spaces, tabs, newlines, backticks, asterisks or underscores; then
// an issue reference. It is broader than GitHub's matcher on purpose.
func ClosingPhrases(text string) []Phrase {
	var out []Phrase
	for i := 0; i < len(text); {
		end := phraseAt(text, i)
		if end < 0 {
			_, size := utf8.DecodeRuneInString(text[i:])
			i += size
			continue
		}
		out = append(out, Phrase{Text: text[i:end], Line: 1 + strings.Count(text[:i], "\n")})
		i = end
	}
	return out
}

// phraseAt returns the end of the phrase starting at i, or -1 for none.
func phraseAt(text string, i int) int {
	if prev, _ := utf8.DecodeLastRuneInString(text[:i]); i > 0 && wordRune(prev) {
		return -1
	}
	for _, kw := range closingKeywords {
		if len(text)-i < len(kw) || !strings.EqualFold(text[i:i+len(kw)], kw) {
			continue
		}
		j := i + len(kw)
		if next, _ := utf8.DecodeRuneInString(text[j:]); j < len(text) && wordRune(next) {
			return -1 // longer keywords were tried first, so no other fits
		}
		if j < len(text) && text[j] == ':' {
			j++
		}
		for j < len(text) && strings.IndexByte(" \t\r\n`*_", text[j]) >= 0 {
			j++
		}
		if m := issueRefRe.FindString(text[j:]); m != "" {
			return j + len(m)
		}
		return -1
	}
	return -1
}
