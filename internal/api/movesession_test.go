package api

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/sessionmove"
	"github.com/dspv/caprock/internal/store"
)

// The order a move runs in (ADR-137): whatever goes wrong, the session it
// left is not ended and nothing is left at either end.

type fakeLeaving struct {
	st        MoveState
	m         MoveManifest
	data      [moveFiles]string
	calls     []string
	finishErr error
}

func (f *fakeLeaving) state(context.Context) (MoveState, error) { return f.st, nil }
func (f *fakeLeaving) pack(context.Context, []string) (string, MoveManifest, error) {
	f.calls = append(f.calls, "pack")
	for i, d := range f.data {
		f.m.Files[i].Size = int64(len(d))
	}
	return "p", f.m, nil
}
func (f *fakeLeaving) read(_ context.Context, _ string, file int, off int64) ([]byte, error) {
	return []byte(f.data[file][off : off+1]), nil
}
func (f *fakeLeaving) finished(context.Context, string, store.SessionMove) (MoveEnd, error) {
	f.calls = append(f.calls, "finished")
	return MoveEnd{Stopped: true}, f.finishErr
}
func (f *fakeLeaving) drop(context.Context, string) { f.calls = append(f.calls, "drop") }

type fakeArriving struct {
	l        MoveLook
	got      [moveFiles]string
	calls    []string
	answers  []MoveProgress
	answerEr error
	cloned   string
}

func (f *fakeArriving) look(context.Context, MoveState) (MoveLook, error) { return f.l, nil }
func (f *fakeArriving) begin(context.Context, MoveManifest) (string, error) {
	f.calls = append(f.calls, "begin")
	return "i", nil
}
func (f *fakeArriving) write(_ context.Context, _ string, file int, off int64, b []byte) error {
	if int(off) != len(f.got[file]) {
		return errors.New("a part out of place")
	}
	f.got[file] += string(b)
	return nil
}
func (f *fakeArriving) start(ctx context.Context, id string) (MoveProgress, error) {
	f.calls = append(f.calls, "start")
	return f.progress(ctx, id)
}
func (f *fakeArriving) progress(context.Context, string) (MoveProgress, error) {
	if len(f.answers) == 0 {
		return MoveProgress{}, f.answerEr
	}
	p := f.answers[0]
	f.answers = f.answers[1:]
	return p, nil
}
func (f *fakeArriving) drop(context.Context, string) { f.calls = append(f.calls, "drop") }
func (f *fakeArriving) clone(_ context.Context, addr string) error {
	f.cloned, f.l.Repo = addr, "/repo"
	return nil
}

func moveEnds(t *testing.T) (*Server, *fakeLeaving, *fakeArriving) {
	t.Helper()
	poll, lost := movePoll, moveLostFor
	movePoll, moveLostFor = time.Millisecond, 0
	t.Cleanup(func() { movePoll, moveLostFor = poll, lost })
	out := &fakeLeaving{st: MoveState{Computer: "M1", Live: true, Owned: true, Checkout: sessionmove.Checkout{CloneURL: "git@x:o/r.git"}}, data: [moveFiles]string{"pack", "talk"}}
	in := &fakeArriving{l: MoveLook{MoveReady: MoveReady{Installed: true}, Repo: "/repo"},
		answers: []MoveProgress{{State: moveWorking}, {State: moveDone, Arrived: &MoveArrived{SessionID: "s2"}}}}
	return &Server{d: Deps{Log: slog.New(slog.DiscardHandler)}}, out, in
}

func TestMoveEndsTheOriginalLast(t *testing.T) {
	s, out, in := moveEnds(t)
	res, err := s.runMove(context.Background(), moveAsk{Session: "s1", To: "m5"}, out, in, "M5", func(any) {})
	if err != nil || res.SessionID != "s2" || !res.Stopped || res.Machine != "m5" {
		t.Fatalf("%+v %v", res, err)
	}
	if in.got != out.data {
		t.Errorf("arrived %q", in.got)
	}
	if got := strings.Join(out.calls, " ") + " | " + strings.Join(in.calls, " "); got != "pack finished | begin start" {
		t.Errorf("order: %s", got)
	}
}

func TestMoveThatDoesNotStartThereLeavesTheOriginal(t *testing.T) {
	for name, c := range map[string]struct {
		answers []MoveProgress
		err     error
		state   string
	}{
		"failed there":      {answers: []MoveProgress{{State: moveFailed, Error: "no claude"}}, state: "error"},
		"stopped answering": {err: &moveErr{state: "offline", msg: "gone"}, state: "unknown"},
		"restarted there":   {answers: []MoveProgress{{State: moveWorking}}, err: &moveErr{state: "gone", msg: errMoveGone.Error()}, state: "unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			s, out, in := moveEnds(t)
			in.answers, in.answerEr = c.answers, c.err
			_, err := s.runMove(context.Background(), moveAsk{Session: "s1", To: "m5"}, out, in, "M5", func(any) {})
			var me *moveErr
			if !errors.As(err, &me) || me.state != c.state {
				t.Fatalf("%v", err)
			}
			if got := strings.Join(out.calls, " ") + " | " + strings.Join(in.calls, " "); got != "pack drop | begin start drop" {
				t.Errorf("order: %s", got)
			}
		})
	}
}

// A request to start that never arrived is sent again, not waited for.
func TestMoveAsksToStartAgain(t *testing.T) {
	s, out, in := moveEnds(t)
	in.answers = []MoveProgress{{State: moveReceiving}, {State: moveReceiving}, {State: moveWorking}, {State: moveDone, Arrived: &MoveArrived{SessionID: "s2"}}}
	if _, err := s.runMove(context.Background(), moveAsk{Session: "s1", To: "m5"}, out, in, "M5", func(any) {}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(in.calls, " "); got != "begin start start" {
		t.Errorf("order: %s", got)
	}
}

func TestMoveWithNoCopyThereAsksBeforeCloning(t *testing.T) {
	s, out, in := moveEnds(t)
	in.l.Repo = ""
	_, err := s.runMove(context.Background(), moveAsk{Session: "s1", To: "m5"}, out, in, "M5", func(any) {})
	var me *moveErr
	if !errors.As(err, &me) || me.state != "missing" || in.cloned != "" || len(out.calls) != 0 {
		t.Fatalf("%v, cloned %q, %v", err, in.cloned, out.calls)
	}
	if _, err := s.runMove(context.Background(), moveAsk{Session: "s1", To: "m5", Clone: true}, out, in, "M5", func(any) {}); err != nil || in.cloned != "git@x:o/r.git" {
		t.Fatalf("%v, cloned %q", err, in.cloned)
	}
}

func TestMoveOfASessionInATurnWaits(t *testing.T) {
	s, out, in := moveEnds(t)
	out.st.Refusal, out.st.Wait = "in a turn", true
	_, _, c := s.checkMove(context.Background(), out, in, "M5")
	if c.State != "wait" || c.Refusal != "in a turn" {
		t.Errorf("%+v", c)
	}
	if _, err := s.runMove(context.Background(), moveAsk{Session: "s1", To: "m5"}, out, in, "M5", func(any) {}); err == nil || len(out.calls) != 0 {
		t.Errorf("%v %v", err, out.calls)
	}
}

// What arrives is written only where its file has got to, and starts only
// when it is what was sent.
func TestMovePartsArriveWhole(t *testing.T) {
	s := &Server{d: Deps{DataDir: t.TempDir(), Log: slog.New(slog.DiscardHandler)}}
	id, j, err := s.movesIn.add(s.moveRoot(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(src, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	want, err := sumFile(src)
	if err != nil {
		t.Fatal(err)
	}
	j.m.Files = [moveFiles]MoveFile{want, want}
	for i := range moveFiles {
		if err := os.WriteFile(j.path(i), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		file int
		off  int64
		text string
		ok   bool
	}{{0, 0, "hel", true}, {0, 0, "hel", false}, {0, 3, "lo!", false}, {0, 3, "lo", true}, {2, 0, "x", false}, {1, 0, "hexxo", true}} {
		if _, err := s.moveWrite(id, c.file, c.off, []byte(c.text)); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if _, err := s.moveStart(id); err == nil {
		t.Error("started with a file that is not what was sent")
	}
	if !s.movesIn.drop(id) {
		t.Error("not dropped")
	}
	if left, _ := os.ReadDir(s.moveRoot()); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	if _, err := s.moveProgress(id); !errors.Is(err, errMoveGone) {
		t.Errorf("a dropped move: %v", err)
	}
}
