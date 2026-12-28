package bundle

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/smoyerx/adp/internal/model"
)

// Git's modes for a regular file, an executable one and a symbolic link.
const (
	ModeFile = "100644"
	ModeExec = "100755"
	ModeLink = "120000"
)

// BlobHash is git's hash of a blob holding data, as git hash-object gives
// it.
func BlobHash(data []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// Tree is what a repository commits when Install writes b into it (#3's
// design, adp check and the installed skills): each skill's files under
// .agents/skills/, the install script, and, with links, each .claude/skills/
// link, by path from the repository's root, ordered by path.
func Tree(b Bundle, links bool) []model.TreeEntry {
	out := []model.TreeEntry{{Path: ScriptPath, Mode: ModeExec, OID: BlobHash(b.Script)}}
	for _, s := range b.Skills {
		for _, p := range s.Paths() {
			out = append(out, model.TreeEntry{Path: SkillsDir + "/" + s.Name + "/" + p, Mode: ModeFile, OID: BlobHash(s.Files[p])})
		}
		if links {
			out = append(out, model.TreeEntry{Path: LinksDir + "/" + s.Name, Mode: ModeLink, OID: BlobHash([]byte(LinkTarget(s.Name)))})
		}
	}
	slices.SortFunc(out, func(a, b model.TreeEntry) int { return strings.Compare(a.Path, b.Path) })
	return out
}
