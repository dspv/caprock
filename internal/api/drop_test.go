package api

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/peers"
)

// dropLines reads the NDJSON POST /v1/m/{id}/drop answers with.
type dropLine struct {
	Total   int64    `json:"total"`
	Files   int      `json:"files"`
	Skipped int      `json:"skipped"`
	Sent    int64    `json:"sent"`
	Paths   []string `json:"paths"`
	Error   string   `json:"error"`
	Status  string   `json:"status"`
}

func dropLines(t *testing.T, body []byte) []dropLine {
	t.Helper()
	var out []dropLine
	sc := bufio.NewScanner(bytes.NewReader(body))
	for sc.Scan() {
		var l dropLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			t.Fatalf("not a JSON line: %q", sc.Text())
		}
		out = append(out, l)
	}
	if len(out) == 0 {
		t.Fatalf("no lines: %q", body)
	}
	return out
}

// dropFar is the other computer: a daemon with session s1 in dir.
func dropFar(t *testing.T) (*Server, string) {
	t.Helper()
	e := newEnv(t)
	dir := t.TempDir()
	e.seed(t, dir)
	return e.api, dir
}

func dropBody(t *testing.T, paths ...string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"session": "s1", "paths": paths})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func dropWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A file and a folder dropped on a session on another computer land in that
// session's folder there, under dropped/, with the folder's structure, in
// parts; a name already there is kept and the new one suffixed; a link is
// left out; and the answer is the paths there.
func TestDropFilesAndAFolderOnAnotherComputer(t *testing.T) {
	far, dir := dropFar(t)
	fm := &fakeMachines{status: "online", far: far}
	s := machinesServer(t, fm)

	src := t.TempDir()
	notes := filepath.Join(src, "notes.txt")
	dropWrite(t, notes, []byte("the brief"))
	big := make([]byte, dropSendChunk*2+123) // three parts
	if _, err := rand.Read(big); err != nil {
		t.Fatal(err)
	}
	assets := filepath.Join(src, "assets")
	dropWrite(t, filepath.Join(assets, "a", "b.bin"), big)
	dropWrite(t, filepath.Join(assets, "empty.txt"), nil)
	if err := os.MkdirAll(filepath.Join(assets, "hollow"), 0o755); err != nil {
		t.Fatal(err)
	}
	linked := os.Symlink(notes, filepath.Join(assets, "link.txt")) == nil
	// Already there: never written over.
	dropWrite(t, filepath.Join(dir, dropFolderName, "notes.txt"), []byte("theirs"))

	w := serve(s, local("POST", "/v1/m/mini/drop", dropBody(t, notes, assets)))
	if w.Code != http.StatusOK {
		t.Fatalf("drop: %d %s", w.Code, w.Body)
	}
	lines := dropLines(t, w.Body.Bytes())
	head, last := lines[0], lines[len(lines)-1]
	if head.Total != int64(len(big))+9 || head.Files != 3 {
		t.Fatalf("head: %+v", head)
	}
	if linked && head.Skipped != 1 {
		t.Fatalf("the link was not left out: %+v", head)
	}
	if last.Error != "" {
		t.Fatalf("failed: %+v", last)
	}
	var sent int64
	for _, l := range lines[1 : len(lines)-1] {
		if l.Sent <= sent {
			t.Fatalf("progress went backwards: %+v", lines)
		}
		sent = l.Sent
	}
	if sent != head.Total || len(lines) < 5 {
		t.Fatalf("progress: sent %d of %d in %d lines", sent, head.Total, len(lines))
	}
	want := []string{filepath.Join(dir, dropFolderName, "notes-2.txt"), filepath.Join(dir, dropFolderName, "assets")}
	if strings.Join(last.Paths, "|") != strings.Join(want, "|") {
		t.Fatalf("paths: %q, want %q", last.Paths, want)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, dropFolderName, "notes.txt")); string(b) != "theirs" {
		t.Fatalf("the file already there changed: %q", b)
	}
	if b, _ := os.ReadFile(want[0]); string(b) != "the brief" {
		t.Fatalf("notes: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(want[1], "a", "b.bin")); !bytes.Equal(b, big) {
		t.Fatalf("the large file arrived as %d bytes, not the %d sent", len(b), len(big))
	}
	if st, err := os.Stat(filepath.Join(want[1], "empty.txt")); err != nil || st.Size() != 0 {
		t.Fatalf("the empty file: %v", err)
	}
	if st, err := os.Stat(filepath.Join(want[1], "hollow")); err != nil || !st.IsDir() {
		t.Fatalf("the empty folder: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(want[1], "link.txt")); !os.IsNotExist(err) {
		t.Fatalf("a link was sent: %v", err)
	}
	far.dropMu.Lock()
	open := len(far.drops)
	far.dropMu.Unlock()
	if open != 0 {
		t.Fatalf("%d drops still open there", open)
	}
}

// A computer whose Caprock predates drops answers 404 for the route: the
// drop says to update it there, at once, rather than hang or type a path.
func TestDropOnAnOlderComputerSaysUpdate(t *testing.T) {
	fm := &fakeMachines{status: "online", far: http.NotFoundHandler()}
	s := machinesServer(t, fm)
	src := filepath.Join(t.TempDir(), "a.txt")
	dropWrite(t, src, []byte("x"))
	w := serve(s, local("POST", "/v1/m/mini/drop", dropBody(t, src)))
	lines := dropLines(t, w.Body.Bytes())
	last := lines[len(lines)-1]
	if last.Status != "update" || !strings.Contains(last.Error, "update Caprock on Mac mini") {
		t.Fatalf("an older computer: %+v", last)
	}
}

// What an older Caprock's gate answers a computer for a route it does not
// know is 403: read as "update" for a computer linked as a controller there,
// and passed on as a refusal for one linked as a viewer.
func TestDropRefusalWords(t *testing.T) {
	ctl := peers.Status{Name: "Win PC", Version: "0.224.1", Kind: "machine", Role: "controller"}
	if e := dropFailure(&dropHTTPErr{status: 403, msg: "nope"}, ctl, true); e.state != "update" || !strings.Contains(e.msg, "runs Caprock 0.224.1") {
		t.Fatalf("controller: %+v", e)
	}
	viewer := ctl
	viewer.Role = "viewer"
	if e := dropFailure(&dropHTTPErr{status: 403, msg: "this device may only read"}, viewer, true); e.state != "refused" || !strings.Contains(e.msg, "may only read") {
		t.Fatalf("viewer: %+v", e)
	}
	// A computer newer than this one names this one.
	if e := dropFailure(&dropHTTPErr{status: 400, msg: "x", v: 2}, ctl, true); e.state != "update" || !strings.Contains(e.msg, "on this computer") {
		t.Fatalf("newer there: %+v", e)
	}
}

// A part that fails there cancels the drop there: nothing half-written is left.
func TestDropCancelledWhenAPartFails(t *testing.T) {
	far, dir := dropFar(t)
	var parts atomic.Int32
	fm := &fakeMachines{status: "online", far: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/chunk") && parts.Add(1) > 1 {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot write: disk full"})
			return
		}
		far.ServeHTTP(w, r)
	})}
	s := machinesServer(t, fm)
	src := filepath.Join(t.TempDir(), "big.bin")
	dropWrite(t, src, make([]byte, dropSendChunk*2))
	w := serve(s, local("POST", "/v1/m/mini/drop", dropBody(t, src)))
	lines := dropLines(t, w.Body.Bytes())
	last := lines[len(lines)-1]
	if !strings.Contains(last.Error, "disk full") || len(last.Paths) != 0 {
		t.Fatalf("a failed part: %+v", last)
	}
	ents, _ := os.ReadDir(filepath.Join(dir, dropFolderName))
	if len(ents) != 0 {
		t.Fatalf("left behind there: %v", ents)
	}
}

// Over the limit, the drop is refused here before anything is sent.
func TestDropOverTheLimitIsRefusedHere(t *testing.T) {
	fm := &fakeMachines{status: "online", far: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("sent to the computer: %s", r.URL.Path)
	})}
	s := machinesServer(t, fm)
	src := filepath.Join(t.TempDir(), "huge.bin")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	// Sparse where the file system allows: nothing is written.
	if err := f.Truncate(dropLimit + 1); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	w := serve(s, local("POST", "/v1/m/mini/drop", dropBody(t, src)))
	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), "at most 1.0 GB") {
		t.Fatalf("over the limit: %d %s", w.Code, w.Body)
	}
	if w := serve(s, local("POST", "/v1/m/mini/drop", dropBody(t, "relative/path"))); w.Code != http.StatusBadRequest {
		t.Fatalf("a relative path: %d %s", w.Code, w.Body)
	}
}

// The receiving side's own checks, called as the laptop calls them.
func TestDropProtocolChecks(t *testing.T) {
	far, dir := dropFar(t)
	call := func(method, path string, body any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		w := serve(far, local(method, path, string(b)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	one := func(v int, session string, tops []dropTop, files []dropFileSpec) dropBegin {
		return dropBegin{V: v, Session: session, Tops: tops, Files: files}
	}
	file := []dropTop{{Name: "a.txt"}}
	sized := []dropFileSpec{{Top: 0, Size: 4}}
	if code, out := call("POST", "/v1/drop", one(2, "s1", file, sized)); code != 400 || out["v"] != float64(1) {
		t.Fatalf("another version: %d %v", code, out)
	}
	if code, _ := call("POST", "/v1/drop", one(1, "nope", file, sized)); code != http.StatusConflict {
		t.Fatalf("an unknown session: %d", code)
	}
	for _, bad := range []dropBegin{
		one(1, "s1", []dropTop{{Name: ".."}}, sized),
		one(1, "s1", []dropTop{{Name: "a/b"}}, sized),
		one(1, "s1", []dropTop{{Name: "x", Dir: true}}, []dropFileSpec{{Top: 0, Path: "../escape", Size: 1}}),
		one(1, "s1", []dropTop{{Name: "x", Dir: true}}, []dropFileSpec{{Top: 0, Path: "/abs", Size: 1}}),
		one(1, "s1", []dropTop{{Name: "x", Dir: true}}, []dropFileSpec{{Top: 0, Path: "f", Size: 1}, {Top: 0, Path: "f/g", Size: 1}}),
		one(1, "s1", file, nil),
	} {
		if code, out := call("POST", "/v1/drop", bad); code != 400 {
			t.Errorf("%+v: %d %v", bad, code, out)
		}
	}
	if code, _ := call("POST", "/v1/drop", one(1, "s1", file, []dropFileSpec{{Top: 0, Size: dropLimit + 1}})); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over the limit: %d", code)
	}

	code, out := call("POST", "/v1/drop", one(1, "s1", file, sized))
	if code != 200 {
		t.Fatalf("begin: %d %v", code, out)
	}
	id := out["id"].(string)
	path := filepath.Join(dir, dropFolderName, "a.txt")
	if ps := out["paths"].([]any); len(ps) != 1 || ps[0] != path {
		t.Fatalf("paths: %v", ps)
	}
	part := func(off int64, data string) (int, map[string]any) {
		return call("POST", "/v1/drop/"+id+"/chunk", map[string]any{"file": 0, "off": off, "data": base64.StdEncoding.EncodeToString([]byte(data))})
	}
	if code, _ := part(0, "ab"); code != 200 {
		t.Fatalf("part: %d", code)
	}
	if code, out := part(0, "ab"); code != http.StatusConflict || out["written"] != float64(2) {
		t.Fatalf("a part sent twice: %d %v", code, out)
	}
	if code, _ := part(2, "cde"); code != 400 {
		t.Fatalf("past the size: %d", code)
	}
	if code, _ := call("POST", "/v1/drop/"+id+"/done", struct{}{}); code != http.StatusConflict {
		t.Fatalf("done while incomplete: %d", code)
	}
	if code, _ := call("DELETE", "/v1/drop/"+id, nil); code != http.StatusNoContent {
		t.Fatalf("cancel: %d", code)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cancel left %s: %v", path, err)
	}
	if code, _ := part(2, "cd"); code != http.StatusNotFound {
		t.Fatalf("a part after cancel: %d", code)
	}
}

// Names already taken get a number before the extension; a folder gets it
// at the end; a dotfile keeps its dot.
func TestReserveDropName(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name string
		dir  bool
		want []string
	}{
		{"report.pdf", false, []string{"report.pdf", "report-2.pdf", "report-3.pdf"}},
		{"assets", true, []string{"assets", "assets-2"}},
		{".env", false, []string{".env", ".env-2"}},
		{"archive.tar.gz", false, []string{"archive.tar.gz", "archive.tar-2.gz"}},
	} {
		for _, want := range c.want {
			got, err := reserveDropName(dir, c.name, c.dir)
			if err != nil || got != filepath.Join(dir, want) {
				t.Errorf("%s: %q %v, want %s", c.name, got, err, want)
			}
		}
	}
}

// A drop left idle is removed with what it reserved.
func TestIdleDropsAreSwept(t *testing.T) {
	far, dir := dropFar(t)
	b, _ := json.Marshal(dropBegin{V: 1, Session: "s1", Tops: []dropTop{{Name: "a.txt"}}, Files: []dropFileSpec{{Size: 3}}})
	if w := serve(far, local("POST", "/v1/drop", string(b))); w.Code != 200 {
		t.Fatalf("begin: %d %s", w.Code, w.Body)
	}
	far.dropMu.Lock()
	for _, j := range far.drops {
		j.touched = j.touched.Add(-dropIdle - 1)
	}
	far.dropMu.Unlock()
	far.sweepDrops(time.Now())
	if _, err := os.Stat(filepath.Join(dir, dropFolderName, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("an idle drop was kept: %v", err)
	}
}
