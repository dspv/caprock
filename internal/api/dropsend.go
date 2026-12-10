package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/peers"
)

// Files and folders dropped on a session that runs on another computer
// (issue #1346), the sending side: the desktop app hands the page the
// dropped files' paths on this machine, the page asks this daemon to send
// them, and this daemon reads them and sends them through that computer's
// link with drop.go's four calls. The page types the paths that computer
// answers with, as it types a local drop's own.
//
// The bytes travel inside the channel every request to that computer
// already takes (remote.Client, ADR-067): end-to-end encrypted, in frames
// of at most 60 KB that interleave with the terminal's, so a large drop does
// not stall the session it is for. Each part is dropSendChunk of a file.

// dropSendChunk is how much of a file one part carries: small enough that a
// part never holds the channel for long, large enough that a gigabyte is a
// thousand requests rather than a hundred thousand.
const dropSendChunk = 1 << 20

// dropCallWait bounds one call to the other computer, so a drop whose
// computer went quiet fails with a reason instead of hanging.
var dropCallWait = 2 * time.Minute

// dropPlan is what a drop sends: the items, every file under them with its
// path here, the folders (empty ones too), and what was left out.
type dropPlan struct {
	tops    []dropTop
	files   []dropFileSpec
	local   []string // files[i]'s path on this machine
	dirs    []dropDirSpec
	total   int64
	skipped int
}

// errDropTooBig is a drop over dropLimit or dropMaxFiles.
var errDropTooBig = errors.New("too big")

// planDrop walks the dropped paths: a file is itself, a folder everything
// under it. Symbolic links are skipped — followed, one link could send a
// whole disk, or the same files twice — as are sockets, devices and names
// another computer could not write (dropName); each is counted in skipped.
// It stops as soon as the drop is over either limit.
func planDrop(paths []string) (dropPlan, error) {
	var p dropPlan
	for _, abs := range paths {
		if !filepath.IsAbs(abs) {
			return p, fmt.Errorf("%q is not a full path", abs)
		}
		abs = filepath.Clean(abs)
		info, err := os.Lstat(abs)
		if err != nil {
			return p, fmt.Errorf("%s: %w", filepath.Base(abs), bareErr(err))
		}
		name := filepath.Base(abs)
		if dropName(name) != nil || (!info.Mode().IsRegular() && !info.IsDir()) {
			p.skipped++
			continue
		}
		top := len(p.tops)
		if info.Mode().IsRegular() {
			p.tops = append(p.tops, dropTop{Name: name})
			if err := p.addFile(top, "", abs, info.Size()); err != nil {
				return p, err
			}
			continue
		}
		p.tops = append(p.tops, dropTop{Name: name, Dir: true})
		err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return fmt.Errorf("cannot read %s: %w", path, bareErr(err))
			}
			if path == abs {
				return nil
			}
			rel, rerr := filepath.Rel(abs, path)
			if rerr != nil {
				return rerr
			}
			rel = filepath.ToSlash(rel)
			if dropName(d.Name()) != nil {
				p.skipped++
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			switch {
			case d.IsDir():
				p.dirs = append(p.dirs, dropDirSpec{Top: top, Path: rel})
				return nil
			case d.Type().IsRegular():
				fi, ierr := d.Info()
				if ierr != nil {
					return ierr
				}
				return p.addFile(top, rel, path, fi.Size())
			default:
				// A link (never followed: WalkDir does not), a socket, a device.
				p.skipped++
				return nil
			}
		})
		if err != nil {
			return p, err
		}
	}
	if len(p.tops) == 0 {
		return p, errors.New("nothing to send: links and special files are left out")
	}
	return p, nil
}

// bareErr is a path error's reason without the path, which the message
// already names; any other error as it is.
func bareErr(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func (p *dropPlan) addFile(top int, rel, abs string, size int64) error {
	p.files = append(p.files, dropFileSpec{Top: top, Path: rel, Size: size})
	p.local = append(p.local, abs)
	p.total += size
	if p.total > dropLimit {
		return fmt.Errorf("%w: more than %s; a drop takes at most %s", errDropTooBig, humanBytes(p.total), humanBytes(dropLimit))
	}
	if len(p.files) > dropMaxFiles {
		return fmt.Errorf("%w: more than %d files; a drop takes at most %d", errDropTooBig, dropMaxFiles, dropMaxFiles)
	}
	return nil
}

// dropSendErr is why a drop failed, with the state the page shows it in:
// "update" (a Caprock on one side that the other cannot drop to), "offline",
// "refused", "timeout", or "error".
type dropSendErr struct {
	msg, state string
}

func (e *dropSendErr) Error() string { return e.msg }

// dropHTTPErr is a refusal from the other computer: its status and words.
type dropHTTPErr struct {
	status int
	msg    string
	v      int
}

func (e *dropHTTPErr) Error() string { return e.msg }

// dropCall makes one call to computer id and decodes its answer into out.
func (s *Server) dropCall(ctx context.Context, id, method, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, dropCallWait)
	defer cancel()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://caprock"+path, rd)
	if err != nil {
		return err
	}
	req.URL = &url.URL{Path: path}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := s.d.Machines.Do(id, req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
			V     int    `json:"v"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = strings.TrimSpace(string(data))
		}
		if e.Error == "" {
			e.Error = res.Status
		}
		return &dropHTTPErr{status: res.StatusCode, msg: e.Error, v: e.V}
	}
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.Unmarshal(data, out)
}

// dropUpdate is the refusal of a computer whose Caprock cannot take a drop.
func dropUpdate(st peers.Status) *dropSendErr {
	runs := ""
	if st.Version != "" {
		runs = " runs Caprock " + st.Version + ", which"
	}
	return &dropSendErr{state: "update", msg: fmt.Sprintf("%s%s cannot take dropped files yet: update Caprock on %s", st.Name, runs, st.Name)}
}

// dropFailure turns an error from a call into what the page says. Begin's
// refusals say more: an older Caprock there has no such route, which its
// router answers 404 or 405 and its gate, for a computer, 403.
func dropFailure(err error, st peers.Status, begin bool) *dropSendErr {
	var de *dropSendErr
	if errors.As(err, &de) {
		return de
	}
	var he *dropHTTPErr
	if errors.As(err, &he) {
		switch {
		case he.v != 0 && he.v != dropVersion:
			return &dropSendErr{state: "update", msg: fmt.Sprintf("%s takes dropped files in a newer way: update Caprock on this computer", st.Name)}
		case begin && (he.status == http.StatusNotFound || he.status == http.StatusMethodNotAllowed || he.status == http.StatusNotImplemented):
			return dropUpdate(st)
		case begin && he.status == http.StatusForbidden && st.Role != pairing.RoleViewer && st.Kind == pairing.KindMachine:
			return dropUpdate(st)
		case he.status == http.StatusForbidden:
			return &dropSendErr{state: "refused", msg: st.Name + ": " + he.msg}
		}
		return &dropSendErr{state: "error", msg: st.Name + ": " + he.msg}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &dropSendErr{state: machineTimeout, msg: fmt.Sprintf("%s did not answer in time (%s)", st.Name, dropCallWait)}
	}
	state := "error"
	switch machineErrStatus(err) {
	case http.StatusServiceUnavailable:
		state = "offline"
	case http.StatusBadGateway:
		state = "refused"
	}
	return &dropSendErr{state: state, msg: st.Name + ": " + err.Error()}
}

// sendDrop sends plan to computer id for session there and answers the
// paths there, one per dropped item. progress is told the bytes sent so far
// after each part. On any failure — the caller leaving included — what was
// begun there is cancelled.
func (s *Server) sendDrop(ctx context.Context, id string, st peers.Status, session string, plan dropPlan, progress func(int64)) ([]string, error) {
	var begun dropBegun
	if err := s.dropCall(ctx, id, http.MethodPost, "/v1/drop", dropBegin{V: dropVersion, Session: session, Tops: plan.tops, Files: plan.files, Dirs: plan.dirs}, &begun); err != nil {
		return nil, dropFailure(err, st, true)
	}
	if begun.V != dropVersion || begun.ID == "" {
		return nil, dropUpdate(st)
	}
	finished := false
	defer func() {
		if finished {
			return
		}
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), machineLeaveWait)
		defer cancel()
		_ = s.dropCall(cctx, id, http.MethodDelete, "/v1/drop/"+begun.ID, nil, nil)
	}()
	size := dropSendChunk
	if begun.Chunk > 0 && begun.Chunk < size {
		size = begun.Chunk
	}
	buf := make([]byte, size)
	var sent int64
	part := "/v1/drop/" + begun.ID + "/chunk"
	for i, local := range plan.local {
		if err := ctx.Err(); err != nil {
			return nil, &dropSendErr{state: "error", msg: "cancelled"}
		}
		fh, err := os.Open(local)
		if err != nil {
			return nil, &dropSendErr{state: "error", msg: fmt.Sprintf("cannot read %s: %v", filepath.Base(local), bareErr(err))}
		}
		var off int64
		for {
			n, rerr := io.ReadFull(fh, buf)
			if n > 0 {
				if off+int64(n) > plan.files[i].Size {
					_ = fh.Close()
					return nil, &dropSendErr{state: "error", msg: filepath.Base(local) + " grew while it was being sent: drop it again"}
				}
				body := map[string]any{"file": i, "off": off, "data": base64.StdEncoding.EncodeToString(buf[:n])}
				if err := s.dropCall(ctx, id, http.MethodPost, part, body, nil); err != nil {
					_ = fh.Close()
					return nil, dropFailure(err, st, false)
				}
				off += int64(n)
				sent += int64(n)
				progress(sent)
			}
			if rerr == io.EOF || rerr == io.ErrUnexpectedEOF {
				break
			}
			if rerr != nil {
				_ = fh.Close()
				return nil, &dropSendErr{state: "error", msg: fmt.Sprintf("cannot read %s: %v", filepath.Base(local), rerr)}
			}
		}
		_ = fh.Close()
		if off != plan.files[i].Size {
			return nil, &dropSendErr{state: "error", msg: filepath.Base(local) + " shrank while it was being sent: drop it again"}
		}
	}
	var done struct {
		Paths []string `json:"paths"`
	}
	if err := s.dropCall(ctx, id, http.MethodPost, "/v1/drop/"+begun.ID+"/done", struct{}{}, &done); err != nil {
		return nil, dropFailure(err, st, false)
	}
	finished = true
	return done.Paths, nil
}

// handleMachineDrop is POST /v1/m/{id}/drop {session, paths}: the dropped
// paths on this machine, sent to session on computer id. Refusals before
// anything is sent are JSON errors; from then on the answer is NDJSON, one
// line per step, so the page can show progress while it goes:
//
//	{"total": bytes, "files": n, "skipped": n}
//	{"sent": bytes}                              after each part
//	{"paths": [...]}                             the last line, on success
//	{"error": "...", "status": "update"|...}     the last line, on failure
//
// Loopback only, like every route that reaches another computer: this reads
// any file the user's account can, and sends it to the computer they linked.
func (s *Server) handleMachineDrop(w http.ResponseWriter, r *http.Request) {
	if !s.machinesLocal(w, r) {
		return
	}
	var req struct {
		Session string   `json:"session"`
		Paths   []string `json:"paths"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || req.Session == "" || len(req.Paths) == 0 {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"session": "<id there>", "paths": ["<full path here>", …]}`))
		return
	}
	id := r.PathValue("id")
	st, err := s.d.Machines.Get(id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such computer"})
		return
	}
	plan, err := planDrop(req.Paths)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, errDropTooBig) {
			code = http.StatusRequestEntityTooLarge
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	enc := json.NewEncoder(w)
	line := func(v any) {
		_ = enc.Encode(v)
		if flusher != nil {
			flusher.Flush()
		}
	}
	line(map[string]any{"total": plan.total, "files": len(plan.files), "skipped": plan.skipped})
	paths, err := s.sendDrop(r.Context(), id, st, req.Session, plan, func(n int64) { line(map[string]int64{"sent": n}) })
	if err != nil {
		var de *dropSendErr
		if !errors.As(err, &de) {
			de = &dropSendErr{state: "error", msg: err.Error()}
		}
		s.d.Log.Info("drop not sent", "component", "api", "machine", id, "state", de.state, "err", de.msg)
		line(map[string]string{"error": de.msg, "status": de.state})
		return
	}
	s.MachineChanged(id)
	s.d.Log.Info("drop sent", "component", "api", "machine", id, "files", len(plan.files), "bytes", plan.total)
	line(map[string][]string{"paths": paths})
}
