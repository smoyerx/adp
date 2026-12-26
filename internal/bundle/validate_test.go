package bundle

import (
	"strings"
	"testing"
	"testing/fstest"
)

const goodSkill = `---
name: adp-x
description: Use it for x.
metadata:
  adp-version: "{{adp-version}}"
---
Requires adp {{adp-version}}. See [the CLI](references/cli.md).
`

// refCLI is TestValidate's references/cli.md, with one heading to link to.
const refCLI = "# Calling\n\n## 1. Calling it\n\ncli\n"

// Links and citations in a shared reference are checked too, relative to the
// reference's own directory.
func TestValidateReferences(t *testing.T) {
	cases := []struct {
		name string
		ref  string
		want string
	}{
		{"valid", refCLI + "See [writes](writes.md#4-when-it-fails), [above](#1-calling-it) and step 2.\n", ""},
		{"broken link", "[x](missing.md)\n", "missing.md"},
		{"broken same-file anchor", "[x](#nowhere)\n", "#nowhere"},
		{"broken fragment", "[x](writes.md#5-gone)\n", "#5-gone"},
		{"prose citation", "Follow [x](writes.md), steps 1 to 3.\n", "link to its heading"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"adp-x/SKILL.md":             {Data: []byte(goodSkill)},
				"adp-x/references/cli.md":    {Data: []byte(c.ref)},
				"adp-x/references/writes.md": {Data: []byte("## 4. When it fails\n\nx\n")},
			}
			errs := Validate(fsys, "adp-x")
			if c.want == "" {
				if len(errs) > 0 {
					t.Fatalf("errors: %v", errs)
				}
				return
			}
			found := false
			for _, e := range errs {
				found = found || (strings.Contains(e.Error(), c.want) && strings.Contains(e.Error(), "references/cli.md"))
			}
			if !found {
				t.Errorf("want an error in references/cli.md naming %q, got %v", c.want, errs)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	long := strings.Repeat("x", 1025)
	cases := []struct {
		name  string
		dir   string
		skill string
		want  string
	}{
		{"valid", "adp-x", goodSkill, ""},
		{"no frontmatter", "adp-x", "# x\n", "frontmatter"},
		{"name not the directory", "adp-y", goodSkill, "name"},
		{"uppercase name", "Adp-X", strings.Replace(goodSkill, "adp-x", "Adp-X", 1), "name"},
		{"leading hyphen", "-adp", strings.Replace(goodSkill, "adp-x", "-adp", 1), "name"},
		{"double hyphen", "adp--x", strings.Replace(goodSkill, "adp-x", "adp--x", 1), "name"},
		{"no description", "adp-x", strings.Replace(goodSkill, "description: Use it for x.\n", "", 1), "description"},
		{"long description", "adp-x", strings.Replace(goodSkill, "Use it for x.", long, 1), "description"},
		{"unknown field", "adp-x", strings.Replace(goodSkill, "metadata:", "version: 1\nmetadata:", 1), "version"},
		{"metadata not a string", "adp-x", strings.Replace(goodSkill, `"{{adp-version}}"`, "1", 1), "metadata"},
		{"broken link", "adp-x", goodSkill + "[x](references/none.md)\n", "references/none.md"},
		{"link outside the skill", "adp-x", goodSkill + "[x](../other/SKILL.md)\n", "outside"},
		{"good fragment", "adp-x", goodSkill + "[x](references/cli.md#1-calling-it)\n", ""},
		{"broken fragment", "adp-x", goodSkill + "[x](references/cli.md#none)\n", "#none"},
		{"broken same-file anchor", "adp-x", goodSkill + "[x](#nowhere)\n", "#nowhere"},
		{"prose citation", "adp-x", goodSkill + "Follow `cli.md` section 2.\n", "link to its heading"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				c.dir + "/SKILL.md":          {Data: []byte(c.skill)},
				c.dir + "/references/cli.md": {Data: []byte(refCLI)},
				"other/SKILL.md":             {Data: []byte("x\n")},
			}
			errs := Validate(fsys, c.dir)
			if c.want == "" {
				if len(errs) > 0 {
					t.Fatalf("errors: %v", errs)
				}
				return
			}
			found := false
			for _, e := range errs {
				found = found || strings.Contains(e.Error(), c.want)
			}
			if !found {
				t.Errorf("want an error naming %q, got %v", c.want, errs)
			}
		})
	}
}
