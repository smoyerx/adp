package bundle

import (
	"strings"
	"testing"
)

const goodGlossary = `# Glossary: X

The project's opening, which doesn't ship.

## ADP's vocabulary

The terms that ship.

**Alpha** — The first.

**Beta** — The second,
over two lines.

## For developing ADP

**Gamma** — For developing only.
`

func TestVocabulary(t *testing.T) {
	got, err := Vocabulary([]byte(goodGlossary))
	if err != nil {
		t.Fatal(err)
	}
	want := "# ADP's vocabulary\n\nThe terms that ship.\n\n**Alpha** — The first.\n\n**Beta** — The second,\nover two lines.\n"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestVocabularyErrors(t *testing.T) {
	cases := []struct {
		name, glossary, want string
	}{
		{"entry before the sections", strings.Replace(goodGlossary, "The project's opening", "**Stray** — Nowhere.\n\nThe project's opening", 1), "Stray"},
		{"another heading", strings.Replace(goodGlossary, "**Beta**", "## Other\n\n**Beta**", 1), "## Other"},
		{"no vocabulary section", strings.Replace(goodGlossary, "## ADP's vocabulary\n", "", 1), "## ADP's vocabulary"},
		{"no developing section", strings.Replace(goodGlossary, "## For developing ADP\n", "", 1), "## For developing ADP"},
		{"out of order", "# G\n\n## For developing ADP\n\n**A** — a.\n\n## ADP's vocabulary\n\n**B** — b.\n", "## ADP's vocabulary"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Vocabulary([]byte(c.glossary))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want one naming %q", err, c.want)
			}
		})
	}
}
