package gitremote

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Stamp changes whenever something Lookup's answer for the checkout at root
// was read from does: its HEAD, the repository's settings, the remotes'
// default branches. It reads files and runs no git. "" when it cannot tell
// (no .git at root, or a repository whose refs are not files), and then only
// asking again answers.
func Stamp(root string) string {
	dir := filepath.Join(root, ".git")
	fi, err := os.Stat(dir)
	if err != nil {
		return ""
	}
	if !fi.IsDir() { // a linked worktree or a submodule names its folder in the file
		b, err := os.ReadFile(dir)
		if err != nil {
			return ""
		}
		to, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
		if !ok {
			return ""
		}
		if dir = filepath.FromSlash(strings.TrimSpace(to)); !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
	}
	common := dir
	if b, err := os.ReadFile(filepath.Join(dir, "commondir")); err == nil {
		if common = filepath.FromSlash(strings.TrimSpace(string(b))); !filepath.IsAbs(common) {
			common = filepath.Join(dir, common)
		}
	}
	head, err := os.ReadFile(filepath.Join(dir, "HEAD"))
	if err != nil {
		return ""
	}
	if _, err := os.Stat(filepath.Join(common, "reftable")); err == nil {
		return ""
	}
	var b strings.Builder
	b.Write(head)
	add := func(path string) {
		if fi, err := os.Stat(path); err == nil {
			b.WriteString(strconv.FormatInt(fi.ModTime().UnixNano(), 36) + "-" + strconv.FormatInt(fi.Size(), 36))
		}
		b.WriteByte('|')
	}
	add(filepath.Join(common, "config"))
	add(filepath.Join(dir, "config.worktree"))
	remotes, _ := os.ReadDir(filepath.Join(common, "refs", "remotes"))
	for _, r := range remotes {
		b.WriteString(r.Name())
		add(filepath.Join(common, "refs", "remotes", r.Name(), "HEAD"))
	}
	return b.String()
}
