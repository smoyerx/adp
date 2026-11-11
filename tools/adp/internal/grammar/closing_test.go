package grammar

import (
	"reflect"
	"testing"
)

// TestClosingPhrases is #32's spec §3.6, rows KW1–KW6, and the matcher's
// edges (#32's design, Closing-keyword phrases and adp check).
func TestClosingPhrases(t *testing.T) {
	p := func(text string, line int) Phrase { return Phrase{Text: text, Line: line} }
	tests := []struct {
		name string
		text string
		want []Phrase
	}{
		{"KW1 Closes", "Closes #11", []Phrase{p("Closes #11", 1)}},
		{"KW1 fixes:", "fixes: #11", []Phrase{p("fixes: #11", 1)}},
		{"KW1 RESOLVED", "RESOLVED #11", []Phrase{p("RESOLVED #11", 1)}},
		{"KW1 closing", "closing #11", []Phrase{p("closing #11", 1)}},
		{"KW1 Fix:#11", "Fix:#11", []Phrase{p("Fix:#11", 1)}},
		{"KW2 owner/repo", "fix o/r#11", []Phrase{p("fix o/r#11", 1)}},
		{"KW2 github.com URL", "Fixes https://github.com/o/r/issues/11", []Phrase{p("Fixes https://github.com/o/r/issues/11", 1)}},
		{"KW2 other host", "resolves https://ghe.example.com/o/r/issues/11", []Phrase{p("resolves https://ghe.example.com/o/r/issues/11", 1)}},
		{"KW3 #22's prose", "`closeout` can close #10", []Phrase{p("close #10", 1)}},
		{"KW3 backticked reference", "close `#10`", []Phrase{p("close `#10", 1)}},
		{"KW3 bold keyword", "**Fixes** #10", []Phrase{p("Fixes** #10", 1)}},
		{"KW4 fenced code block", "Text.\n\n```\nCloses #11\n```\n", []Phrase{p("Closes #11", 4)}},
		{"KW4 HTML comment", "<!-- Closes #11 -->", []Phrase{p("Closes #11", 1)}},
		{"KW5 closeout", "closeout #10", nil},
		{"KW5 prefix", "prefix #10", nil},
		{"KW5 words between", "closes the ticket #10", nil},
		{"KW5 keyword after", "#11 fixes it", nil},
		{"KW5 ADP-Ticket line", "ADP-Ticket: #11", nil},
		{"KW6 PR URL", "fixes https://github.com/o/r/pull/5", nil},

		// The matcher's edges.
		{"start and end of text", "fix #1", []Phrase{p("fix #1", 1)}},
		{"keyword at the end", "this is what we fix", nil},
		{"keyword then nothing", "fixes:", nil},
		{"across a newline, line of the keyword", "a\nCloses\n#11", []Phrase{p("Closes\n#11", 2)}},
		{"CRLF lines", "a\r\nb\r\nFixes #3\r\n", []Phrase{p("Fixes #3", 3)}},
		{"underscore joined", "fix_#10", nil},
		{"underscore separator", "fix _#10", []Phrase{p("fix _#10", 1)}},
		{"letter before", "éfix #1", nil},
		{"digit before", "2fix #1", nil},
		{"underscore before", "_fix #1", nil},
		{"digit after", "fix2 #1", nil},
		{"punctuation before", "(fixes #1)", []Phrase{p("fixes #1", 1)}},
		{"hash without digits", "fixes #", nil},
		{"hash then letters", "fixes #abc", nil},
		{"two colons", "fixes:: #1", nil},
		{"space before colon", "fixes : #1", nil},
		{"several on a line", "fixes #1 and resolves #2", []Phrase{p("fixes #1", 1), p("resolves #2", 1)}},
		{"list after the first", "Closes #11, #12", []Phrase{p("Closes #11", 1)}},
		{"owner and repo with dots and dashes", "Fixes my-org/my.repo#7", []Phrase{p("Fixes my-org/my.repo#7", 1)}},
		{"http URL", "closed http://h/o/r/issues/9", []Phrase{p("closed http://h/o/r/issues/9", 1)}},
		{"URL with no number", "fixes https://github.com/o/r/issues/", nil},
		{"URL with too few parts", "fixes https://github.com/o/issues/1", nil},
		{"empty", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClosingPhrases(tt.text); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ClosingPhrases(%q) = %+v, want %+v", tt.text, got, tt.want)
			}
		})
	}
}
