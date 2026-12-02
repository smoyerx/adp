package bundle

import (
	"bytes"
	"fmt"
	"strings"
)

const (
	vocabularyHeading = "## ADP's vocabulary"
	developingHeading = "## For developing ADP"
)

// Vocabulary returns what a built skill ships as references/glossary.md: a
// "# ADP's vocabulary" heading, then every line of the glossary's ADP's
// vocabulary section, its introduction and its entries unchanged (ADR
// 209-copy-references-and-vocabulary-into-each-skill). It fails, naming the
// term, on an entry before the first section, since it can't place it; and,
// naming the heading, on any other ## heading, or on either section missing or
// the two out of order.
func Vocabulary(glossary []byte) ([]byte, error) {
	const (
		opening = iota
		vocabulary
		developing
	)
	at := opening
	var out []string
	for _, line := range strings.Split(string(glossary), "\n") {
		switch {
		case line == vocabularyHeading:
			if at != opening {
				return nil, fmt.Errorf("%q must come before %q, and only once", vocabularyHeading, developingHeading)
			}
			at = vocabulary
			continue
		case line == developingHeading:
			if at != vocabulary {
				return nil, fmt.Errorf("%q must come after %q, and only once", developingHeading, vocabularyHeading)
			}
			at = developing
			continue
		case strings.HasPrefix(line, "## "):
			return nil, fmt.Errorf("%q isn't one of the glossary's two sections, %q and %q", line, vocabularyHeading, developingHeading)
		case at == opening && strings.HasPrefix(line, "**"):
			term := line
			if i := strings.Index(line[2:], "**"); i >= 0 {
				term = line[2 : i+2]
			}
			return nil, fmt.Errorf("the entry %q is in neither %q nor %q", term, vocabularyHeading, developingHeading)
		}
		if at == vocabulary {
			out = append(out, line)
		}
	}
	switch at {
	case opening:
		return nil, fmt.Errorf("the glossary has no %q section", vocabularyHeading)
	case vocabulary:
		return nil, fmt.Errorf("the glossary has no %q section", developingHeading)
	}
	body := bytes.TrimRight([]byte(strings.Join(out, "\n")), "\n")
	return append([]byte("# ADP's vocabulary\n"), append(body, '\n')...), nil
}
