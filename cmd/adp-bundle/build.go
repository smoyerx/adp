package main

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/smoyerx/adp/internal/bundle"
	"github.com/smoyerx/adp/internal/cli"
)

// build checks the codes the source cites, builds every skill in src's
// skills/ at version, and writes each into out, returning the skills' names
// in order. Every skill is put together and checked before anything is
// written, so an error writes nothing. Other entries in out are untouched.
func build(src fs.FS, version, out string) ([]string, error) {
	if errs := checkCodes(src, cli.Codes(), nonCodes); len(errs) > 0 {
		return nil, joinErrs(errs)
	}
	skills, err := bundle.BuildSkills(src, version)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	var names []string
	for _, s := range skills {
		if err := bundle.WriteSkill(out, s); err != nil {
			return nil, err
		}
		names = append(names, s.Name)
	}
	return names, nil
}

func joinErrs(errs []error) error {
	msgs := make([]string, len(errs))
	for i, e := range errs {
		msgs[i] = e.Error()
	}
	return errors.New(strings.Join(msgs, "; "))
}
