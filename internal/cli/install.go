package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/smoyerx/adp"
	"github.com/smoyerx/adp/internal/bundle"
)

// CodeInstallDowngrade is the error code of an adp install refused because
// the installed skills are newer than adp (#3's design, The bundle and adp
// install).
const CodeInstallDowngrade = "install-downgrade"

func newInstall(asJSON *bool) *cobra.Command {
	var claude bool
	cmd := &cobra.Command{
		Use:   "install [<dir>] [--claude]",
		Short: "Write this adp's skills and install script into a repository",
		Long: `adp install writes the skills of its own version into the repository at <dir>, or the
current directory: each skill to .agents/skills/adp-<name>/. It rewrites every adp-* skill
there, and removes each one this version doesn't have. It leaves every other skill alone.

It also writes .adp/install.sh, the script that installs the adp these skills need, and touches
nothing else in .adp/.

With --claude, or when .claude/skills/ already has an adp-* entry, it also makes each
.claude/skills/adp-<name> a relative symbolic link to the skill's directory, and removes the
adp-* entries for skills this version doesn't have.

It refuses, and writes nothing, when an installed skill's version is newer than its own.
It needs no clone, network or GitHub. Commit what it writes.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errors.New("adp install takes at most one directory")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			dir, err := filepath.Abs(dir)
			if err != nil {
				return err
			}
			if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
				return fmt.Errorf("%s isn't a directory", dir)
			}
			b, err := bundle.Build(adp.Source, adp.Version())
			if err != nil {
				return fmt.Errorf("bug in adp: its skills don't build: %w", err)
			}
			got, err := bundle.Install(dir, b, claude)
			if err != nil {
				return err
			}
			if *asJSON {
				return writeJSON(cmd.OutOrStdout(), envelope{Version: adp.Version(), Command: "install",
					Result: map[string]any{"dir": dir, "skills": got.Skills, "removed": got.Removed, "links": got.Links, "script": bundle.ScriptPath}})
			}
			installText(cmd.OutOrStdout(), dir, got)
			return nil
		},
	}
	cmd.Flags().BoolVar(&claude, "claude", false, "also link each skill from .claude/skills/")
	return cmd
}

func installText(w io.Writer, dir string, got bundle.Installed) {
	fmt.Fprintf(w, "adp %s installed into %s:\n", adp.Version(), dir)
	for _, s := range got.Skills {
		fmt.Fprintf(w, "  wrote %s/%s\n", bundle.SkillsDir, s)
	}
	for _, s := range got.Removed {
		fmt.Fprintf(w, "  removed %s/%s\n", bundle.SkillsDir, s)
	}
	fmt.Fprintf(w, "  wrote %s\n", bundle.ScriptPath)
	if got.Links {
		fmt.Fprintf(w, "links: %s/, one per skill\n", bundle.LinksDir)
	} else {
		fmt.Fprintln(w, "links: none")
	}
}
