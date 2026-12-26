package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/sessionmove"
	"github.com/dspv/caprock/internal/store"
)

// A session continued on another of the owner's computers (ADR-137): the
// conversation, the commits that computer lacks and what is not committed
// yet, through the link the two already have.
//
// A move has two ends. The one the session leaves packs it; the one it goes
// to rebuilds the checkout as a new worktree, writes the conversation under a
// new id and resumes it there. The daemon the user clicked on runs the move
// (movesessionrun.go) and is either end, or neither. This file is both ends:
// what each does, and the routes a linked computer asks it through.
//
//	leaving  POST   /v1/move/state               {v, session}               → MoveState
//	         POST   /v1/move/pack                {v, session, known}        → {id, manifest}
//	         POST   /v1/move/pack/{id}/part      {file, off}                → {data: base64}
//	         POST   /v1/move/pack/{id}/finished  {session, name}            → MoveEnd
//	         DELETE /v1/move/pack/{id}                                      → 204
//	arriving POST   /v1/move/look                {v, checkout, have, mode}  → MoveLook
//	         POST   /v1/move/in                  {manifest}                 → {id}
//	         POST   /v1/move/in/{id}/part        {file, off, data: base64}  → {written}
//	         POST   /v1/move/in/{id}/start       {}                         → MoveProgress
//	         GET    /v1/move/in/{id}                                        → MoveProgress
//	         DELETE /v1/move/in/{id}                                        → 204
//
// The session it leaves is ended only once the new one runs, and only when
// Caprock started it (rule 7); its files, branch and conversation stay.

const (
	// MoveVersion is the protocol above.
	MoveVersion = 1
	// movePart is the bytes one part carries.
	movePart = 1 << 20
	// moveFilesMax caps what one move carries, packed.
	moveFilesMax = 512 << 20
	// moveIdle is how long a move with no request may wait before what it
	// holds is removed; a finished one's answer is kept as long.
	moveIdle = 30 * time.Minute
	// moveMaxJobs bounds the moves open at once, at either end.
	moveMaxJobs = 4
	// moveDirName is the folder under the data directory they are kept in.
	moveDirName = "moves"
)

// The two files of a move, in the manifest's order.
const (
	moveGit = iota
	moveTalk
	moveFiles
)

// Their names in a move's folder.
const (
	MoveGitFile  = "git.pack"
	MoveTalkFile = "conversation.gz"
)

var moveFileNames = [moveFiles]string{MoveGitFile, MoveTalkFile}

// MoveState is the session to move, as the computer it is on says it stands.
type MoveState struct {
	V int `json:"v"`
	// Computer is that computer's name.
	Computer string `json:"computer"`
	Name     string `json:"name,omitempty"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
	// Mode is the permission mode it last ran in, "" for Claude Code's own.
	Mode     string               `json:"mode,omitempty"`
	Checkout sessionmove.Checkout `json:"checkout"`
	// Have are commits of its history, for the other computer to say which
	// it has.
	Have []string `json:"have,omitempty"`
	// ConversationBytes is the transcript's size on disk.
	ConversationBytes int64 `json:"conversation_bytes"`
	// Live says it still runs; Owned that Caprock started it, so the move
	// ends it there.
	Live  bool `json:"live"`
	Owned bool `json:"owned"`
	// Shells and Monitors are its background work, which ends with it.
	Shells   int `json:"shells,omitempty"`
	Monitors int `json:"monitors,omitempty"`
	// Refusal is why it cannot move, in words. Wait says it can once what
	// Refusal names is over: a turn, a subagent.
	Refusal string `json:"refusal,omitempty"`
	Wait    bool   `json:"wait,omitempty"`
}

// MoveManifest is what travels, but for the two files' bytes.
type MoveManifest struct {
	V        int                  `json:"v"`
	Session  string               `json:"session"`
	Computer string               `json:"computer"`
	Name     string               `json:"name,omitempty"`
	Model    string               `json:"model,omitempty"`
	Effort   string               `json:"effort,omitempty"`
	Mode     string               `json:"mode,omitempty"`
	Checkout sessionmove.Checkout `json:"checkout"`
	Work     sessionmove.Work     `json:"work"`
	// ConversationBytes is how much of the transcript was packed: when it
	// has grown by the end, the session was used meanwhile.
	ConversationBytes int64               `json:"conversation_bytes"`
	Files             [moveFiles]MoveFile `json:"files"`
}

// MoveFile is one file of a move.
type MoveFile struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// MoveReady is whether Claude Code can go on here.
type MoveReady struct {
	// Installed: the claude command is on this computer.
	Installed bool `json:"installed"`
	// SignedOut: no sign-in is to be seen for the subscription it would run
	// on. Not certain — an API key in the environment looks the same — so it
	// is said, not refused.
	SignedOut bool `json:"signed_out,omitempty"`
	// Asks says the session's mode skips permissions and this computer has
	// not accepted Claude Code's warning about that: it starts in the
	// ordinary mode, which asks.
	Asks bool `json:"asks,omitempty"`
}

// MoveLook is what the computer a session would go to answers.
type MoveLook struct {
	V        int    `json:"v"`
	Computer string `json:"computer"`
	MoveReady
	// Repo is its copy of the repository, "" when it has none among its
	// projects.
	Repo string `json:"repo,omitempty"`
	// Known are the offered commits it has.
	Known []string `json:"known,omitempty"`
}

// MoveArrived is the session as it now runs on the other computer.
type MoveArrived struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Branch    string `json:"branch"`
	// Renamed says why the branch is not the one it had: "in use", "ahead"
	// or "detached" (sessionmove.Placed).
	Renamed string `json:"renamed,omitempty"`
	Asks    bool   `json:"asks,omitempty"`
}

// MoveProgress is a move's state on the computer it goes to.
type MoveProgress struct {
	// State is receiving, working, done or failed.
	State   string       `json:"state"`
	Arrived *MoveArrived `json:"arrived,omitempty"`
	Error   string       `json:"error,omitempty"`
}

const (
	moveReceiving = "receiving"
	moveWorking   = "working"
	moveDone      = "done"
	moveFailed    = "failed"
)

// MoveEnd is what became of the session that was moved, where it was.
type MoveEnd struct {
	// Stopped: Caprock ended it. LeftRunning: it still runs, because
	// Caprock did not start it, or because it was used while it moved
	// (UsedMeanwhile), so ending it would lose that.
	Stopped       bool `json:"stopped"`
	LeftRunning   bool `json:"left_running,omitempty"`
	UsedMeanwhile bool `json:"used_meanwhile,omitempty"`
}

// ErrMoveNotFound: no such session here.
var ErrMoveNotFound = errors.New("no such session on this computer")

// SessionMover is the daemon's part of a move, implemented by the agent
// controller. A sessionmove.Refusal from any of them is said to the user.
type SessionMover interface {
	MoveState(ctx context.Context, id string) (MoveState, error)
	// MovePack writes the two files into dir (moveFileNames) and answers
	// the manifest without their sums.
	MovePack(ctx context.Context, id string, known []string, dir string) (MoveManifest, error)
	// MoveFinished ends the session here and records where it went.
	MoveFinished(ctx context.Context, m MoveManifest, to store.SessionMove) (MoveEnd, error)
	MoveReady(mode string) MoveReady
	// MoveReceive rebuilds the checkout beside repo, writes the
	// conversation and starts the session. On an error nothing is left.
	MoveReceive(ctx context.Context, m MoveManifest, repo, dir string) (MoveArrived, error)
	MoveComputer() string
}

// moveJob is one end of a move under way: packed and being read, or being
// written and then started.
type moveJob struct {
	mu sync.Mutex
	// dir is the move's own folder, "" once its files are gone.
	dir      string
	m        MoveManifest
	repo     string
	written  [moveFiles]int64
	progress MoveProgress
	touched  time.Time
	// closed: its files are gone. Read under the jobs' lock alone.
	closed atomic.Bool
}

func (j *moveJob) path(file int) string { return filepath.Join(j.dir, moveFileNames[file]) }

// moveJobs are one end's moves, by id.
type moveJobs struct {
	mu   sync.Mutex
	jobs map[string]*moveJob
}

func (js *moveJobs) get(id string) *moveJob {
	js.mu.Lock()
	defer js.mu.Unlock()
	return js.jobs[id]
}

// add makes a move's folder under root and files it. Stale ones go first.
func (js *moveJobs) add(root string, now time.Time) (string, *moveJob, error) {
	js.sweep(now)
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", nil, err
	}
	id := hex.EncodeToString(b[:])
	js.mu.Lock()
	defer js.mu.Unlock()
	open := 0
	for _, j := range js.jobs {
		if !j.closed.Load() {
			open++
		}
	}
	if open >= moveMaxJobs {
		return "", nil, sessionmove.Refusal{Msg: "too many sessions are being moved at once: wait for one to finish"}
	}
	j := &moveJob{dir: filepath.Join(root, id), touched: now, progress: MoveProgress{State: moveReceiving}}
	if err := os.MkdirAll(j.dir, 0o700); err != nil {
		return "", nil, err
	}
	if js.jobs == nil {
		js.jobs = map[string]*moveJob{}
	}
	js.jobs[id] = j
	js.sweepLater(id)
	return id, j, nil
}

// drop forgets a move and removes its files. One being started is left: it
// cleans up after itself, and its answer is still wanted.
func (js *moveJobs) drop(id string) bool {
	js.mu.Lock()
	j := js.jobs[id]
	js.mu.Unlock()
	if j == nil {
		return true
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.progress.State == moveWorking {
		return false
	}
	j.clear()
	js.mu.Lock()
	delete(js.jobs, id)
	js.mu.Unlock()
	return true
}

// clear removes the move's files; the job's lock is held.
func (j *moveJob) clear() {
	if j.dir != "" {
		_ = os.RemoveAll(j.dir)
		j.dir = ""
		j.closed.Store(true)
	}
}

// sweepLater has a move nobody finishes removed once it has been idle, with
// or without another one to prompt it.
func (js *moveJobs) sweepLater(id string) {
	time.AfterFunc(moveIdle+time.Minute, func() {
		js.sweep(time.Now())
		if js.get(id) != nil {
			js.sweepLater(id)
		}
	})
}

func (js *moveJobs) sweep(now time.Time) {
	js.mu.Lock()
	var stale []string
	for id, j := range js.jobs {
		if j.mu.TryLock() {
			if now.Sub(j.touched) > moveIdle {
				stale = append(stale, id)
			}
			j.mu.Unlock()
		}
	}
	js.mu.Unlock()
	for _, id := range stale {
		js.drop(id)
	}
}

func (s *Server) moveRoot() string { return filepath.Join(s.d.DataDir, moveDirName) }

// ClearMoves removes what moves cut short by a stopped daemon left behind.
// Called once at start, before any can begin.
func ClearMoves(dataDir string) { _ = os.RemoveAll(filepath.Join(dataDir, moveDirName)) }

func (s *Server) mover() SessionMover {
	m, _ := s.d.Agents.(SessionMover)
	return m
}

// ---- the leaving end

func (s *Server) movePack(ctx context.Context, session string, known []string) (string, MoveManifest, error) {
	id, j, err := s.movesOut.add(s.moveRoot(), time.Now())
	if err != nil {
		return "", MoveManifest{}, err
	}
	j.mu.Lock()
	m, err := s.mover().MovePack(ctx, session, known, j.dir)
	var total int64
	for i := 0; err == nil && i < moveFiles; i++ {
		m.Files[i], err = sumFile(j.path(i))
		total += m.Files[i].Size
	}
	if err == nil && total > moveFilesMax {
		err = sessionmove.Refusal{Msg: fmt.Sprintf("this session packs to %s: a move takes at most %s", humanBytes(total), humanBytes(moveFilesMax))}
	}
	j.m, j.touched = m, time.Now()
	j.mu.Unlock()
	if err != nil {
		s.movesOut.drop(id)
		return "", m, err
	}
	return id, m, nil
}

func sumFile(p string) (MoveFile, error) {
	f, err := os.Open(p)
	if err != nil {
		return MoveFile{}, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return MoveFile{Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, err
}

var errMoveGone = errors.New("that move is over: it finished, was cancelled or waited too long")

func (s *Server) moveRead(id string, file int, off int64) ([]byte, error) {
	j := s.movesOut.get(id)
	if j == nil {
		return nil, errMoveGone
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.dir == "" || file < 0 || file >= moveFiles || off < 0 || off >= j.m.Files[file].Size {
		return nil, errors.New("no such part of this move")
	}
	j.touched = time.Now()
	f, err := os.Open(j.path(file))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b := make([]byte, min(movePart, j.m.Files[file].Size-off))
	_, err = io.ReadFull(io.NewSectionReader(f, off, int64(len(b))), b)
	return b, err
}

func (s *Server) moveFinished(ctx context.Context, id string, to store.SessionMove) (MoveEnd, error) {
	j := s.movesOut.get(id)
	if j == nil {
		return MoveEnd{}, errMoveGone
	}
	j.mu.Lock()
	m := j.m
	j.mu.Unlock()
	end, err := s.mover().MoveFinished(ctx, m, to)
	if err == nil {
		s.movesOut.drop(id)
	}
	return end, err
}

// ---- the arriving end

// moveRepo is this computer's copy of the repository a checkout is of: the
// project whose remote is one of its remotes, else — for a repository with no
// remote — the one that began with the same commits.
func (s *Server) moveRepo(ctx context.Context, c sessionmove.Checkout) (string, error) {
	if s.d.Projects == nil {
		return "", nil
	}
	list, err := s.d.Projects.List(ctx)
	if err != nil {
		return "", err
	}
	var dirs []string
	for _, p := range list {
		if repos := s.d.Projects.Repos(p.ID); len(repos) > 0 {
			dirs = append(dirs, repos...)
		} else if p.Exists && p.Kind == store.ProjectKindRepo {
			dirs = append(dirs, p.Root)
		}
	}
	// Folders macOS guards last: reading one may ask at a screen nobody is at.
	slices.SortStableFunc(dirs, func(a, b string) int {
		switch ga, gb := protectedDir(a), protectedDir(b); {
		case ga == gb:
			return 0
		case gb:
			return -1
		}
		return 1
	})
	for _, dir := range dirs {
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		theirs := sessionmove.Remotes(rctx, dir)
		same := false
		for _, r := range theirs {
			same = same || slices.Contains(c.Remotes, r)
		}
		if !same && len(c.Remotes) == 0 && len(c.Roots) > 0 {
			same = slices.Equal(sessionmove.Roots(rctx, dir), c.Roots)
		}
		cancel()
		if same {
			return dir, nil
		}
	}
	return "", nil
}

func (s *Server) moveLook(ctx context.Context, c sessionmove.Checkout, have []string, mode string) (MoveLook, error) {
	l := MoveLook{V: MoveVersion, Computer: s.mover().MoveComputer(), MoveReady: s.mover().MoveReady(mode)}
	var err error
	if l.Repo, err = s.moveRepo(ctx, c); err != nil || l.Repo == "" {
		return l, err
	}
	l.Known = sessionmove.Known(ctx, l.Repo, have)
	return l, nil
}

func (s *Server) moveBegin(ctx context.Context, m MoveManifest) (string, error) {
	var total int64
	for _, f := range m.Files {
		if f.Size < 0 || len(f.SHA256) != 2*sha256.Size {
			return "", errors.New("the move does not say what it carries")
		}
		total += f.Size
	}
	if total > moveFilesMax {
		return "", sessionmove.Refusal{Msg: fmt.Sprintf("%s: a move takes at most %s", humanBytes(total), humanBytes(moveFilesMax))}
	}
	// Found here again, never taken from the caller.
	repo, err := s.moveRepo(ctx, m.Checkout)
	if err != nil {
		return "", err
	}
	if repo == "" {
		return "", sessionmove.Refusal{Msg: "this repository is not a project on that computer"}
	}
	id, j, err := s.movesIn.add(s.moveRoot(), time.Now())
	if err != nil {
		return "", err
	}
	j.mu.Lock()
	j.m, j.repo = m, repo
	for i := 0; err == nil && i < moveFiles; i++ {
		err = os.WriteFile(j.path(i), nil, 0o600)
	}
	j.mu.Unlock()
	if err != nil {
		s.movesIn.drop(id)
		return "", err
	}
	return id, nil
}

// moveWrite appends a part, which must be where its file has got to.
func (s *Server) moveWrite(id string, file int, off int64, b []byte) (int64, error) {
	j := s.movesIn.get(id)
	if j == nil {
		return 0, errMoveGone
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if file < 0 || file >= moveFiles || j.progress.State != moveReceiving {
		return 0, errors.New("no such part of this move")
	}
	if off != j.written[file] || off+int64(len(b)) > j.m.Files[file].Size {
		return j.written[file], errors.New("that part is not where the file has got to")
	}
	f, err := os.OpenFile(j.path(file), os.O_WRONLY, 0)
	if err != nil {
		return 0, err
	}
	_, err = f.WriteAt(b, off)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, err
	}
	j.written[file] += int64(len(b))
	j.touched = time.Now()
	return j.written[file], nil
}

// moveStart checks the files arrived whole and starts the session in the
// background: a link that drops while it works loses neither the session nor
// its answer. Asked again it only says how it stands.
func (s *Server) moveStart(id string) (MoveProgress, error) {
	j := s.movesIn.get(id)
	if j == nil {
		return MoveProgress{}, errMoveGone
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.progress.State != moveReceiving {
		return j.progress, nil
	}
	for i := range moveFiles {
		got, err := sumFile(j.path(i))
		if err != nil {
			return MoveProgress{}, err
		}
		if got != j.m.Files[i] {
			return MoveProgress{}, errors.New("what arrived is not what was sent: move it again")
		}
	}
	j.progress = MoveProgress{State: moveWorking}
	m, repo, dir := j.m, j.repo, j.dir
	go func() {
		got, err := s.mover().MoveReceive(context.Background(), m, repo, dir)
		j.mu.Lock()
		defer j.mu.Unlock()
		if err != nil {
			j.progress = MoveProgress{State: moveFailed, Error: err.Error()}
			s.d.Log.Warn("a session did not arrive", "component", "move", "from", m.Computer, "session", m.Session, "err", err)
		} else {
			j.progress = MoveProgress{State: moveDone, Arrived: &got}
			s.d.Log.Info("a session arrived", "component", "move", "from", m.Computer, "session", m.Session, "as", got.SessionID, "branch", got.Branch)
		}
		j.clear()
		j.touched = time.Now()
	}()
	return j.progress, nil
}

func (s *Server) moveProgress(id string) (MoveProgress, error) {
	j := s.movesIn.get(id)
	if j == nil {
		return MoveProgress{}, errMoveGone
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.progress, nil
}

// ---- the routes a linked computer asks either end through

// moveCaller lets in only a computer allowed here, through its link
// (carryCaller), and only a daemon that can move sessions.
func (s *Server) moveCaller(w http.ResponseWriter, r *http.Request) bool {
	if !carryCaller(w, r) {
		return false
	}
	return s.requireMover(w)
}

func (s *Server) requireMover(w http.ResponseWriter) bool {
	if s.mover() == nil || s.d.DataDir == "" {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this build cannot move sessions"})
		return false
	}
	return true
}

func moveVersionOK(w http.ResponseWriter, v int) bool {
	if v == MoveVersion {
		return true
	}
	writeJSON(w, http.StatusConflict, map[string]any{"v": MoveVersion,
		"error": fmt.Sprintf("this computer moves sessions in version %d and was asked in version %d", MoveVersion, v)})
	return false
}

func (s *Server) moveAnswer(w http.ResponseWriter, v any, err error) {
	var no sessionmove.Refusal
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, v)
	case errors.As(err, &no):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": no.Msg})
	case errors.Is(err, errMoveGone), errors.Is(err, ErrMoveNotFound):
		writeJSON(w, http.StatusGone, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}

func (s *Server) handleMoveState(w http.ResponseWriter, r *http.Request) {
	var b struct {
		V       int    `json:"v"`
		Session string `json:"session"`
	}
	if !s.moveCaller(w, r) || !decodeLimited(w, r, 4<<10, &b, `{"v", "session"}`) || !moveVersionOK(w, b.V) {
		return
	}
	st, err := s.mover().MoveState(r.Context(), b.Session)
	s.moveAnswer(w, st, err)
}

type movePacked struct {
	ID       string       `json:"id"`
	Manifest MoveManifest `json:"manifest"`
}

func (s *Server) handleMovePack(w http.ResponseWriter, r *http.Request) {
	var b struct {
		V       int      `json:"v"`
		Session string   `json:"session"`
		Known   []string `json:"known"`
	}
	if !s.moveCaller(w, r) || !decodeLimited(w, r, 1<<20, &b, `{"v", "session", "known"}`) || !moveVersionOK(w, b.V) {
		return
	}
	id, m, err := s.movePack(r.Context(), b.Session, b.Known)
	s.moveAnswer(w, movePacked{ID: id, Manifest: m}, err)
}

func (s *Server) handleMovePackPart(w http.ResponseWriter, r *http.Request) {
	var b struct {
		File int   `json:"file"`
		Off  int64 `json:"off"`
	}
	if !s.moveCaller(w, r) || !decodeLimited(w, r, 4<<10, &b, `{"file", "off"}`) {
		return
	}
	data, err := s.moveRead(r.PathValue("id"), b.File, b.Off)
	s.moveAnswer(w, map[string]string{"data": base64.StdEncoding.EncodeToString(data)}, err)
}

func (s *Server) handleMovePackFinished(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Session string `json:"session"`
		Name    string `json:"name"`
	}
	if !s.moveCaller(w, r) || !decodeLimited(w, r, 4<<10, &b, `{"session", "name"}`) {
		return
	}
	// The caller's own link id means nothing here: this computer may not
	// link to where the session went, so there is only its name.
	end, err := s.moveFinished(r.Context(), r.PathValue("id"), store.SessionMove{Name: clipRunes(b.Name, 80), SessionID: b.Session, At: time.Now().UnixMilli()})
	s.moveAnswer(w, end, err)
}

func (s *Server) handleMovePackDrop(w http.ResponseWriter, r *http.Request) {
	if s.moveCaller(w, r) {
		s.movesOut.drop(r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	}
}

type moveLookAsk struct {
	V        int                  `json:"v"`
	Checkout sessionmove.Checkout `json:"checkout"`
	Have     []string             `json:"have"`
	Mode     string               `json:"mode,omitempty"`
}

func (s *Server) handleMoveLook(w http.ResponseWriter, r *http.Request) {
	var b moveLookAsk
	if !s.moveCaller(w, r) || !decodeLimited(w, r, 1<<20, &b, `{"v", "checkout", "have", "mode"}`) || !moveVersionOK(w, b.V) {
		return
	}
	l, err := s.moveLook(r.Context(), b.Checkout, b.Have, b.Mode)
	s.moveAnswer(w, l, err)
}

func (s *Server) handleMoveIn(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Manifest MoveManifest `json:"manifest"`
	}
	if !s.moveCaller(w, r) || !decodeLimited(w, r, 1<<20, &b, `{"manifest"}`) || !moveVersionOK(w, b.Manifest.V) {
		return
	}
	id, err := s.moveBegin(r.Context(), b.Manifest)
	s.moveAnswer(w, map[string]string{"id": id}, err)
}

func (s *Server) handleMoveInPart(w http.ResponseWriter, r *http.Request) {
	var b struct {
		File int    `json:"file"`
		Off  int64  `json:"off"`
		Data string `json:"data"`
	}
	if !s.moveCaller(w, r) || !decodeLimited(w, r, movePart/3*4+(4<<10), &b, `{"file", "off", "data"}`) {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(b.Data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "data is not valid base64"})
		return
	}
	n, err := s.moveWrite(r.PathValue("id"), b.File, b.Off, raw)
	s.moveAnswer(w, map[string]int64{"written": n}, err)
}

func (s *Server) handleMoveInStart(w http.ResponseWriter, r *http.Request) {
	if s.moveCaller(w, r) {
		p, err := s.moveStart(r.PathValue("id"))
		s.moveAnswer(w, p, err)
	}
}

func (s *Server) handleMoveInState(w http.ResponseWriter, r *http.Request) {
	if s.moveCaller(w, r) {
		p, err := s.moveProgress(r.PathValue("id"))
		s.moveAnswer(w, p, err)
	}
}

func (s *Server) handleMoveInDrop(w http.ResponseWriter, r *http.Request) {
	if !s.moveCaller(w, r) {
		return
	}
	if !s.movesIn.drop(r.PathValue("id")) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the session is starting already"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// isMoveTarget reports whether a linked computer lets this one move sessions
// at all: paired as a computer, with control.
func isMoveTarget(kind, role string) bool {
	return kind == pairing.KindMachine && role != pairing.RoleViewer
}
