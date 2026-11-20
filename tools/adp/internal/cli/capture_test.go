package cli

// #86's spec §3.1: adp capture. Each write plan is checked whole, as
// quickfixRows' are, with its warnings; an apply run's url is checked when
// the row gives one.

const captureURL = "https://github.com/acme/shop/issues/31"

func withPaths(paths ...string) func(*fake) {
	return func(f *fake) { f.facts.Paths = append(f.facts.Paths, paths...) }
}

var captureRows = []row{
	writeRow("CP1", nil, []string{"capture"}, writeWant{target: "null", writes: []string{"create an issue with no label"}}),
	writeRow("CP2", withPaths(".github/ISSUE_TEMPLATE/bug.yml"), []string{"capture"},
		writeWant{target: "null", writes: []string{"create an issue with no label"}, warnings: []string{"issue-templates"},
			text: []string{"the default branch has issue templates: .github/ISSUE_TEMPLATE/bug.yml"}}),
	writeRow("CP3", withPaths(".github/ISSUE_TEMPLATE/feature.md"), []string{"capture"},
		writeWant{target: "null", writes: []string{"create an issue with no label"}, warnings: []string{"issue-templates"}}),
	writeRow("CP4", withPaths(".github/ISSUE_TEMPLATE/config.yml"), []string{"capture"},
		writeWant{target: "null", writes: []string{"create an issue with no label"}}),
	// CP5: a template only in the working tree or on another branch isn't
	// in the default branch's head commit, so the paths read don't have it.
	writeRow("CP5", nil, []string{"capture"}, writeWant{target: "null", writes: []string{"create an issue with no label"}}),
	writeRow("CP6", nil, []string{"capture", "--apply", "--create", "--title", "T", "--body-file", "F"},
		writeWant{bodyFile: "The body.\n", made: []string{"create #31, with no label"}, wrote: []string{"create T|The body.\n|"},
			url: captureURL, labels: map[int][]string{31: {}}}),
	writeRow("CP6/stdin", nil, []string{"capture", "--apply", "--create", "--title", "T", "--body-file", "-"},
		writeWant{stdin: "From stdin.", made: []string{"create #31, with no label"}, wrote: []string{"create T|From stdin.|"}, url: captureURL}),
	writeRow("CP6/write-failed", func(f *fake) { f.failAt = 1 }, []string{"capture", "--apply", "--create", "--title", "T", "--body-file", "-"},
		writeWant{errCode: "write-failed", errWrites: []string{"create an issue with no label | not made"}, wrote: []string{"create T||"}}),
	writeRow("CP7", nil, []string{"capture", "--apply", "--create", "--title", "T", "--body-file", "F"},
		writeWant{plan: []string{"capture"}, between: withPaths(".github/ISSUE_TEMPLATE/bug.yml"),
			bodyFile: "The body.\n", made: []string{"create #31, with no label"}, wrote: []string{"create T|The body.\n|"}, url: captureURL}),
	{id: "CP8", args: []string{"capture", "30"}, errMsg: "adp capture takes no issue number"},
	// CP9: the write plan only reads; the live suite checks it with a token
	// that can only read (W1).
	writeRow("CP9", nil, []string{"capture"}, writeWant{target: "null", writes: []string{"create an issue with no label"}, wrote: nil}),
	{id: "CP/create-without-apply", args: []string{"capture", "--create", "--title", "T", "--body-file", "-"}, errMsg: "go only with --apply"},
	{id: "CP/title-without-apply", args: []string{"capture", "--title", "T"}, errMsg: "go only with --apply"},
	{id: "CP/apply-naming-nothing", args: []string{"capture", "--apply"}, errMsg: "--apply needs the write to make: --create"},
	{id: "CP/create-without-title", args: []string{"capture", "--apply", "--create", "--body-file", "-"}, errMsg: "--create needs --title and --body-file"},
	{id: "CP/create-empty-title", args: []string{"capture", "--apply", "--create", "--title", " ", "--body-file", "-"}, errMsg: "--create needs --title and --body-file"},
	{id: "CP/create-without-body", args: []string{"capture", "--apply", "--create", "--title", "T"}, errMsg: "--create needs --title and --body-file"},
	{id: "CP/missing-body-file", args: []string{"capture", "--apply", "--create", "--title", "T", "--body-file", "/no/such/file"}, errMsg: "reading the body"},
}
