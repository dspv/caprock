package obsidian

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/store"
)

// RenderOptions says what a copy holds.
type RenderOptions struct {
	// Subfolder is the folder the files go in, inside the copy's folder.
	Subfolder string
	// Exclude is project labels whose memories are left out.
	Exclude []string
	// Personal is folders labelled Personal: a memory whose session ran in
	// one, or under one, is left out.
	Personal []string
}

// Render is a copy's files: path (slash-separated, from the copy's folder,
// starting with the subfolder) to content, and how many are memories. It
// reads no disk; the same brain renders the same bytes.
func Render(d store.BrainExportData, o RenderOptions) (map[string]string, int) {
	sub := o.Subfolder
	excluded := map[string]bool{}
	for _, p := range o.Exclude {
		excluded[p] = true
	}
	var mems []store.BrainExportMemory
	in := map[int64]int{}
	for _, m := range d.Memories {
		if excluded[m.Source.Project] || underAny(m.Cwd, o.Personal) {
			continue
		}
		in[m.ID] = len(mems)
		mems = append(mems, m)
	}
	names := newNamer()
	memFile := make(map[int64]string, len(mems))
	for _, m := range mems {
		// The id makes a memory's name its own; the title makes it readable.
		memFile[m.ID] = path.Join(sub, dirMemories, names.take(dirMemories, SafeName(m.Title, nameBytes)+" ("+strconv.FormatInt(m.ID, 10)+")")+".md")
	}
	// Entities and projects: index notes for the ones a copied memory has.
	type index struct {
		dir, title, file string
		members          []int64
	}
	ents := map[int64]*index{}
	projects := map[string]*index{}
	project := func(name string) *index {
		k := store.NormTitle(name)
		if k == "" {
			return nil
		}
		if p := projects[k]; p != nil {
			return p
		}
		p := &index{dir: dirProjects, title: name}
		projects[k] = p
		return p
	}
	memProject := map[int64]*index{}
	for _, m := range mems {
		if p := project(m.Source.Project); p != nil {
			memProject[m.ID] = p
			p.members = append(p.members, m.ID)
		}
	}
	type link struct {
		kind string
		to   int64
		out  bool // from this memory to the other one
	}
	related := map[int64][]link{}
	entsOf := map[int64][]*index{}
	addEnt := func(mem, ent int64) {
		e, ok := d.Entities[ent]
		if !ok {
			return
		}
		var ix *index
		if e.Kind == store.BrainProject {
			ix = project(e.Title)
			if ix == nil || memProject[mem] == ix {
				return
			}
		} else {
			if ix = ents[ent]; ix == nil {
				dir := dirTopics
				if e.Kind == store.BrainPerson {
					dir = dirPeople
				}
				ix = &index{dir: dir, title: e.Title}
				ents[ent] = ix
			}
		}
		for _, have := range entsOf[mem] {
			if have == ix {
				return
			}
		}
		entsOf[mem] = append(entsOf[mem], ix)
		ix.members = append(ix.members, mem)
	}
	for _, e := range d.Edges {
		_, fromMem := in[e.From]
		_, toMem := in[e.To]
		switch {
		case fromMem && toMem:
			related[e.From] = append(related[e.From], link{kind: e.Kind, to: e.To, out: true})
			related[e.To] = append(related[e.To], link{kind: e.Kind, to: e.From})
		case fromMem:
			addEnt(e.From, e.To)
		case toMem:
			addEnt(e.To, e.From)
		}
	}
	// Index file names, in a fixed order so a name taken twice goes the
	// same way every time.
	var all []*index
	for _, id := range sortedIDs(ents) {
		all = append(all, ents[id])
	}
	for _, k := range sortedKeys(projects) {
		all = append(all, projects[k])
	}
	for _, ix := range all {
		ix.file = path.Join(sub, ix.dir, names.take(ix.dir, SafeName(ix.title, nameBytes))+".md")
	}
	wl := func(file, text string) string {
		return "[[" + strings.TrimSuffix(file, ".md") + "|" + linkText(text) + "]]"
	}
	memLink := func(id int64) string {
		return wl(memFile[id], mems[in[id]].Title)
	}
	out := make(map[string]string, len(mems)+len(all))
	for _, m := range mems {
		var topics, people []string
		var topicLinks, peopleLinks, projLinks []string
		if p := memProject[m.ID]; p != nil {
			projLinks = append(projLinks, wl(p.file, p.title))
		}
		for _, ix := range entsOf[m.ID] {
			switch ix.dir {
			case dirTopics:
				topics = append(topics, ix.title)
				topicLinks = append(topicLinks, wl(ix.file, ix.title))
			case dirPeople:
				people = append(people, ix.title)
				peopleLinks = append(peopleLinks, wl(ix.file, ix.title))
			case dirProjects:
				projLinks = append(projLinks, wl(ix.file, ix.title))
			}
		}
		fm := []string{
			"id: " + strconv.FormatInt(m.ID, 10),
			"kind: " + yq(m.Kind),
			"title: " + yq(m.Title),
			"project: " + yq(m.Source.Project),
			"date: " + yq(time.UnixMilli(m.CreatedAt).Format("2006-01-02")),
			"keywords: " + yq(nonNil([]string(m.Keywords))),
			"topics: " + yq(nonNil(topics)),
			"people: " + yq(nonNil(people)),
		}
		if m.SupersededBy != 0 {
			fm = append(fm, "superseded_by: "+strconv.FormatInt(m.SupersededBy, 10))
		}
		if m.Source.SessionID != "" {
			fm = append(fm, "source_session: "+yq(m.Source.SessionID))
		}
		var b strings.Builder
		b.WriteString("# " + oneLine(m.Title) + "\n\n")
		if m.SupersededBy != 0 {
			by := "a newer memory"
			if _, ok := in[m.SupersededBy]; ok {
				by = memLink(m.SupersededBy)
			}
			if m.Kind == store.BrainQuestion {
				b.WriteString("> [!success] Answered\n> By " + by + ".\n\n")
			} else {
				b.WriteString("> [!warning] Superseded\n> No longer current: replaced by " + by + ".\n\n")
			}
		}
		if s := strings.TrimSpace(m.Summary); s != "" {
			b.WriteString(s + "\n\n")
		}
		b.WriteString("- Kind: " + m.Kind + "\n")
		if len(projLinks) > 0 {
			b.WriteString("- Project: " + strings.Join(projLinks, ", ") + "\n")
		}
		if len(topicLinks) > 0 {
			b.WriteString("- Topics: " + strings.Join(topicLinks, ", ") + "\n")
		}
		if len(peopleLinks) > 0 {
			b.WriteString("- People: " + strings.Join(peopleLinks, ", ") + "\n")
		}
		if len(m.Keywords) > 0 {
			b.WriteString("- Keywords: " + oneLine(strings.Join(m.Keywords, ", ")) + "\n")
		}
		if rel := related[m.ID]; len(rel) > 0 {
			sort.Slice(rel, func(i, j int) bool {
				if rel[i].to != rel[j].to {
					return rel[i].to < rel[j].to
				}
				return rel[i].kind < rel[j].kind
			})
			b.WriteString("\n## Related\n\n")
			for _, l := range rel {
				older := m.Kind
				if l.out {
					older = mems[in[l.to]].Kind
				}
				b.WriteString("- " + relation(l.kind, l.out, older) + " " + memLink(l.to) + "\n")
			}
		}
		b.WriteString("\n" + footer)
		out[memFile[m.ID]] = seal(fm, b.String())
	}
	for _, ix := range all {
		sort.Slice(ix.members, func(i, j int) bool {
			a, c := mems[in[ix.members[i]]], mems[in[ix.members[j]]]
			if a.CreatedAt != c.CreatedAt {
				return a.CreatedAt > c.CreatedAt
			}
			return a.ID > c.ID
		})
		kind := map[string]string{dirTopics: "topic", dirPeople: "person", dirProjects: "project"}[ix.dir]
		var b strings.Builder
		b.WriteString("# " + oneLine(ix.title) + "\n\n")
		for _, id := range ix.members {
			b.WriteString("- " + memLink(id) + "\n")
		}
		b.WriteString("\n" + footer)
		out[ix.file] = seal([]string{"kind: " + yq(kind), "title: " + yq(ix.title), "memories: " + strconv.Itoa(len(ix.members))}, b.String())
	}
	return out, len(mems)
}

const footer = "*Written by Caprock from 2nd Brain. Caprock keeps this file up to date until you edit it; an edited file is left as you made it.*\n"

// relation names an edge from one memory's side; older is the kind of the
// one the edge goes to. What supersedes a question answers it.
func relation(kind string, out bool, older string) string {
	switch kind {
	case store.EdgeSupersedes:
		if older == store.BrainQuestion {
			if out {
				return "Answers"
			}
			return "Answered by"
		}
		if out {
			return "Replaces"
		}
		return "Replaced by"
	case store.EdgeFollows:
		if out {
			return "Follows"
		}
		return "Followed by"
	case store.EdgeContradicts:
		return "Contradicts"
	case store.EdgePartOf:
		return "Part of"
	case store.EdgeMentions:
		return "Mentions"
	}
	return "Relates to"
}

func sortedIDs[V any](m map[int64]V) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// yq is a YAML value: JSON, which YAML reads as a double-quoted string or
// a flow list, with nothing escaped that need not be.
func yq(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSpace(b.String())
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// linkText is a link's shown text: no character that would end the link.
func linkText(s string) string {
	s = strings.NewReplacer("|", "-", "[", "(", "]", ")", "#", "", "^", "").Replace(oneLine(s))
	if s == "" {
		return "Untitled"
	}
	return s
}

// underAny reports whether dir is one of roots or inside one.
func underAny(dir string, roots []string) bool {
	if dir == "" {
		return false
	}
	dir = filepath.Clean(dir)
	for _, r := range roots {
		if dir == r || strings.HasPrefix(dir, strings.TrimSuffix(r, string(filepath.Separator))+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// namer hands out file names, one per folder, compared folded as a disk
// that ignores case compares them: a second "SQLite" becomes "SQLite (2)".
type namer struct{ taken map[string]bool }

func newNamer() *namer { return &namer{taken: map[string]bool{}} }

func (n *namer) take(dir, name string) string {
	try := name
	for i := 2; n.taken[dir+"/"+strings.ToLower(try)]; i++ {
		try = fmt.Sprintf("%s (%d)", name, i)
	}
	n.taken[dir+"/"+strings.ToLower(try)] = true
	return try
}

// windowsReserved are the names Windows refuses for a file whatever its
// extension.
var windowsReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true,
	"COM0": true, "COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT0": true, "LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
	"COM¹": true, "COM²": true, "COM³": true, "LPT¹": true, "LPT²": true, "LPT³": true,
}

// SafeName makes s a file name every OS takes and Obsidian links to: the
// characters Windows refuses and the ones that break a [[link]] (# ^ [ ] |)
// become spaces, control characters go, no leading or trailing dot or
// space, at most max bytes cut on a character, a reserved Windows name
// prefixed with "_". Every script is kept as it is. "" becomes "Untitled".
func SafeName(s string, max int) string {
	s = strings.ToValidUTF8(s, "")
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*#^[]`, r) {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	s = strings.Join(strings.Fields(b.String()), " ")
	trim := func(s string) string { return strings.Trim(s, ". ") }
	s = trim(s)
	if len(s) > max {
		cut := max
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = trim(s[:cut])
	}
	if s == "" {
		return "Untitled"
	}
	base, _, _ := strings.Cut(s, ".")
	if windowsReserved[strings.ToUpper(strings.TrimRight(base, " "))] {
		s = "_" + s
	}
	return s
}
