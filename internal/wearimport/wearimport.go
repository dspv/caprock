// Package wearimport reads a wearable's text export into 2nd Brain: the file
// the user picked, on this computer, nothing sent anywhere (ADR-128, amended
// 2026-12-18).
//
//   - Limitless: the export's .zip, or one lifelog .md from it. A lifelog is
//     `2025-10-08_07h00m25s_Title.md`: an H1 title, H2/H3 headings (the topic
//     summaries Limitless wrote) and quotes `> [1](#startMs=…&endMs=…): text`
//     (Omi's own importer, BasedHardware/omi backend/utils/imports/limitless.py,
//     read 2026-12-18).
//   - Bee: what `bee sync` writes (bee-computer/bee-cli
//     sources/commands/sync/index.ts, read 2026-12-18), zipped, or one .md of
//     it: conversations/…/ID.md and facts.md.
//
// What was said is not imported, nor where: a title and a summary are.
package wearimport

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/omi"
	"github.com/dspv/caprock/internal/store"
)

// maxFile bounds one .md read; a longer one is not a lifelog.
const maxFile = 16 << 20

// batch is how many items one transaction files.
const batch = 200

// ErrNotExport is a file with nothing of Limitless's or Bee's in it.
var ErrNotExport = errors.New("this is not a Limitless or Bee export: no lifelogs, Bee conversations or Bee facts in it")

// Result is what an import did, by source.
type Result struct {
	Sources map[string]store.ImportSaved `json:"sources"`
}

// Import files the export at p; name is what the file was called.
func Import(ctx context.Context, st *store.Store, p, name string, now time.Time) (Result, error) {
	res := Result{Sources: map[string]store.ImportSaved{}}
	pending := map[string][]store.ImportItem{}
	flush := func(source string) error {
		items := pending[source]
		pending[source] = nil
		return st.WithTx(ctx, func(q store.Querier) error {
			s, err := store.SaveImportItems(ctx, q, source, items, now.UnixMilli())
			if err != nil {
				return err
			}
			t := res.Sources[source]
			t.Added += s.Added
			t.Updated += s.Updated
			t.Unchanged += s.Unchanged
			t.Deleted += s.Deleted
			t.Skipped += s.Skipped
			res.Sources[source] = t
			return nil
		})
	}
	err := files(p, name, func(name string, b []byte) error {
		source, items := Parse(name, b)
		if len(items) == 0 {
			return ctx.Err()
		}
		pending[source] = append(pending[source], items...)
		if len(pending[source]) < batch {
			return ctx.Err()
		}
		return flush(source)
	})
	if err != nil {
		return res, err
	}
	for source, items := range pending {
		if len(items) > 0 {
			if err := flush(source); err != nil {
				return res, err
			}
		}
	}
	if len(res.Sources) == 0 {
		return res, ErrNotExport
	}
	return res, nil
}

// files calls fn for each Markdown or text file of the archive at p, or for p.
func files(p, name string, fn func(name string, b []byte) error) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 4)
	n, _ := io.ReadFull(f, head)
	if n < 4 || !bytes.Equal(head, []byte("PK\x03\x04")) {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
		if err != nil {
			return err
		}
		if len(b) > maxFile {
			return ErrNotExport
		}
		return fn(name, b)
	}
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(f, fi.Size())
	if err != nil {
		return fmt.Errorf("read the archive: %w", err)
	}
	for _, e := range zr.File {
		name := strings.ReplaceAll(e.Name, `\`, "/")
		base := path.Base(name)
		ext := strings.ToLower(path.Ext(base))
		// A Mac's archive carries a "._" twin of each file.
		if e.FileInfo().IsDir() || (ext != ".md" && ext != ".txt") || strings.HasPrefix(base, "._") || e.UncompressedSize64 > maxFile {
			continue
		}
		rc, err := e.Open()
		if err != nil {
			return fmt.Errorf("read %s: %w", base, err)
		}
		b, err := io.ReadAll(io.LimitReader(rc, maxFile))
		_ = rc.Close()
		if err != nil {
			return fmt.Errorf("read %s: %w", base, err)
		}
		if err := fn(name, b); err != nil {
			return err
		}
	}
	return nil
}

var (
	lifelogName = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})_(\d{2})h(\d{2})m(\d{2})s_(.+)$`)
	startMs     = regexp.MustCompile(`\]\(#startMs=(\d{10,16})&`)
	heading     = regexp.MustCompile(`(?m)^(#{1,3})[ \t]+(.+)$`)
	beeConv     = regexp.MustCompile(`^# Conversation (\d+)\s*\n`)
	beeStart    = regexp.MustCompile(`(?m)^- start_time: (\S+)$`)
	beeFact     = regexp.MustCompile(`(?s)^- (.+?)(?: \[[^\]]*\])? \((\d{4}-\d\d-\d\dT[^ ,)]+), id (\d+)\)$`)
)

// Parse reads one file of an export; no items when it is not one Caprock reads.
func Parse(name string, b []byte) (source string, items []store.ImportItem) {
	text := strings.TrimPrefix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\ufeff")
	text = strings.TrimLeft(text, "\n ")
	base := path.Base(strings.ReplaceAll(name, `\`, "/"))
	stem := strings.TrimSuffix(base, path.Ext(base))
	if m := beeConv.FindStringSubmatch(text); m != nil {
		return store.ImportedFromBee, []store.ImportItem{beeConversation(m[1], text)}
	}
	if strings.HasPrefix(text, "# Facts\n") && strings.Contains(text, "\n## Confirmed\n") {
		return store.ImportedFromBee, beeFacts(text)
	}
	if it, ok := lifelog(stem, text); ok {
		return store.ImportedFromLimitless, []store.ImportItem{it}
	}
	return "", nil
}

// lifelog reads a Limitless one. Its id is the second it started, not its
// name: Limitless may retitle it from one export to the next.
func lifelog(stem, text string) (store.ImportItem, bool) {
	var it store.ImportItem
	name := lifelogName.FindStringSubmatch(stem)
	ms := startMs.FindStringSubmatch(text)
	if name == nil && ms == nil {
		return it, false
	}
	if name != nil {
		t, err := time.Parse("2006-01-02 15:04:05", fmt.Sprintf("%s %s:%s:%s", name[1], name[2], name[3], name[4]))
		if err != nil {
			return it, false
		}
		it.ID, it.At, it.Title = t.Format("2006-01-02T15:04:05"), t.UnixMilli(), strings.ReplaceAll(name[5], "-", " ")
	}
	if ms != nil {
		// The quotes carry an absolute time; the name has no zone.
		n, _ := strconv.ParseInt(ms[1], 10, 64)
		it.At = n
		if it.ID == "" {
			it.ID = "ms-" + ms[1]
		}
	}
	var topics []string
	titled := false
	for _, h := range heading.FindAllStringSubmatch(text, -1) {
		t := strings.TrimSpace(h[2])
		switch h[1] {
		case "#":
			if !titled {
				it.Title, titled = t, true
			}
		case "##":
			topics = append(topics, t)
		default:
			topics = append(topics, "- "+t)
		}
	}
	it.Body = strings.Join(topics, "\n")
	if omi.TooShort(it.Title + "\n" + it.Body) {
		it.Noise = store.OmiSkipShort
	}
	return it, true
}

// between is text after from and before the first of to.
func between(text, from string, to ...string) string {
	_, rest, ok := strings.Cut(text, "\n"+from+"\n")
	if !ok {
		return ""
	}
	end := len(rest)
	for _, t := range to {
		if i := strings.Index("\n"+rest, "\n"+t+"\n"); i >= 0 && i < end {
			end = i
		}
	}
	s := strings.TrimSpace(rest[:end])
	if s == "(empty)" {
		return ""
	}
	return s
}

// beeConversation takes the two summaries; not the place, the links or the
// transcriptions.
func beeConversation(id, text string) store.ImportItem {
	short := between(text, "## Short Summary", "## Summary", "## Primary Location")
	long := between(text, "## Summary", "## Primary Location")
	if long == "" {
		long = short
	}
	first := short
	if first == "" {
		first = long
	}
	first, _, _ = strings.Cut(first, "\n")
	it := store.ImportItem{ID: "c" + id, Title: strings.Trim(first, "#* "), Body: long}
	if m := beeStart.FindStringSubmatch(text); m != nil {
		it.At = unixMs(m[1])
	}
	if it.Title == it.Body {
		it.Body = ""
	}
	if omi.TooShort(it.Title + "\n" + it.Body) {
		it.Noise = store.OmiSkipShort
	}
	return it
}

// beeFacts takes the facts the user confirmed in Bee; a pending one is Bee's
// guess.
func beeFacts(text string) []store.ImportItem {
	var out []store.ImportItem
	for _, part := range strings.Split("\n"+between(text, "## Confirmed", "## Pending"), "\n- ")[1:] {
		m := beeFact.FindStringSubmatch("- " + strings.TrimSpace(part))
		if m == nil {
			continue
		}
		it := store.ImportItem{ID: "f" + m[3], Title: m[1], At: unixMs(m[2])}
		if len([]rune(m[1])) > store.BrainTitleRunes || strings.Contains(m[1], "\n") {
			it.Body = m[1]
		}
		out = append(out, it)
	}
	return out
}

func unixMs(s string) int64 {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}
