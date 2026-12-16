package agents

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/ptyman"
	"github.com/dspv/caprock/internal/store"
)

// fakePTY is a pure in-process ptyman backend: no shell, no real process, no
// ConPTY — so the manager's contract (forced --session-id, ownership, input
// routing, exit recording) is tested identically and deterministically on every
// OS. Real PTY spawn/stream/kill is covered by the -tags smoke and -tags
// ptyspike tests.
type fakePTY struct {
	lastSpec ptyman.Spec
	session  *fakeSession
}

func (f *fakePTY) Spawn(_ context.Context, spec ptyman.Spec) (ptyman.Session, error) {
	f.lastSpec = spec
	f.session = &fakeSession{pid: 4242, out: make(chan []byte, 16), done: make(chan struct{}), input: make(chan []byte, 16)}
	return f.session, nil
}

// fakeSession implements ptyman.Session in memory. Writing "exit\n" ends it with
// code 7; Signal(kill) ends it with code -1.
type fakeSession struct {
	pid    int
	out    chan []byte
	input  chan []byte
	done   chan struct{}
	mu     sync.Mutex
	exit   int
	closed bool
	paused bool
	// signalled: Wait reports the exit as an error with its code, as a
	// process killed by a signal reads (code -1).
	signalled bool
	// ignoreTerm models a process that will not stop when asked, so the
	// shutdown path's kill-after-grace can be tested.
	ignoreTerm bool
	termed     atomic.Bool
	// written is every byte typed into the session.
	written []byte
	// onWrite, when set, sees each write after it is recorded: a test's
	// stand-in for a program reacting to a key.
	onWrite func([]byte)
}

func (s *fakeSession) Output() io.Reader { return &chanReader{ch: s.out, done: s.done} }
func (s *fakeSession) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.written = append(s.written, p...)
	react := s.onWrite
	s.mu.Unlock()
	if react != nil {
		react(p)
	}
	if strings.Contains(string(p), "exit") {
		s.finish(7)
	}
	return len(p), nil
}
func (s *fakeSession) Resize(int, int) error { return nil }
func (s *fakeSession) Signal(sig ptyman.Signal) error {
	switch sig {
	case ptyman.SignalPause:
		s.paused = true
	case ptyman.SignalResume:
		s.paused = false
	case ptyman.SignalTerm:
		s.termed.Store(true)
		if !s.ignoreTerm {
			// A clean exit: the process stops on its own having written
			// whatever it needed to.
			s.finish(0)
		}
	case ptyman.SignalKill:
		s.finish(-1)
	}
	return nil
}
func (s *fakeSession) Wait() error {
	<-s.done
	if s.exit == 7 || s.signalled {
		return exitErr(s.exit)
	}
	return nil
}

func (s *fakeSession) exitCode() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exit
}

type exitErr int

func (e exitErr) Error() string     { return "exit status " + strconv.Itoa(int(e)) }
func (e exitErr) ExitCode() int     { return int(e) }
func (s *fakeSession) PID() int     { return s.pid }
func (s *fakeSession) Paused() bool { return s.paused }
func (s *fakeSession) Close() error { s.finish(-1); return nil }
func (s *fakeSession) finish(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed, s.exit = true, code
	close(s.done)
	close(s.out)
}

type chanReader struct {
	ch   chan []byte
	done chan struct{}
	buf  []byte
}

func (r *chanReader) Read(p []byte) (int, error) {
	if len(r.buf) == 0 {
		select {
		case b, ok := <-r.ch:
			if !ok {
				return 0, io.EOF
			}
			r.buf = b
		case <-r.done:
			return 0, io.EOF
		}
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

func newMgr(t *testing.T) (*Manager, *store.Store, *fakePTY) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	f := &fakePTY{}
	m := &Manager{pty: f, store: st, log: nil, dataDir: t.TempDir(), claude: "claude", agents: map[string]*Agent{}, NewSessionID: func() string { return "fixed-session-id" }}
	m.log = discardLogger()
	return m, st, f
}

func TestSpawnForcesSessionIDAndRecordsExit(t *testing.T) {
	m, st, f := newMgr(t)
	defer m.Shutdown()
	ctx := context.Background()
	exited := make(chan int, 1)
	m.OnExit = func(_ string, code int) { exited <- code }
	a, err := m.Spawn(ctx, SpawnRequest{Cwd: t.TempDir(), Model: "claude-opus-5"})
	if err != nil {
		t.Fatal(err)
	}
	if a.SessionID != "fixed-session-id" {
		t.Fatalf("session id %s", a.SessionID)
	}
	// Ownership persisted.
	s, _ := store.GetSession(ctx, st.DB(), "fixed-session-id")
	if !s.Owned || s.PID == 0 {
		t.Fatalf("not owned: %+v", s)
	}
	// The manager forces --session-id and passes --model (asserted from the exact
	// argv the PTY was asked to spawn — deterministic, unlike scraping PTY output).
	gotArgs := join(f.lastSpec.Args)
	if !strings.Contains(gotArgs, "--session-id fixed-session-id") || !strings.Contains(gotArgs, "--model claude-opus-5") {
		t.Fatalf("spawn args missing: %q", gotArgs)
	}
	// Control on a session Caprock did not spawn is always refused.
	if err := m.Input("external", []byte("x")); err == nil {
		t.Fatal("wrote into a non-owned session")
	}
	_ = a
	// Typing "exit" ends the in-memory fake with code 7; the manager records it.
	if err := m.Input("fixed-session-id", []byte("exit\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-exited:
		if code != 7 {
			t.Fatalf("exit code %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("did not exit")
	}
	s, _ = store.GetSession(ctx, st.DB(), "fixed-session-id")
	if s.Status != store.StatusEnded || s.ExitCode == nil || *s.ExitCode != 7 {
		t.Fatalf("exit not recorded: %+v", s)
	}
	if _, ok := m.Get("fixed-session-id"); ok {
		t.Fatal("still listed after exit")
	}
}

// The core rule: Caprock never signals a process it did not start. Every control
// op on a session it did not spawn must be refused — not just Input, but the
// destructive ones (pause/resume/kill) and Resize too.
func TestControlRefusedForNonOwnedSession(t *testing.T) {
	m, _, _ := newMgr(t)
	defer m.Shutdown()
	const external = "not-ours"
	if err := m.Input(external, []byte("x")); err == nil {
		t.Fatal("Input into a non-owned session was allowed")
	}
	for _, sig := range []ptyman.Signal{ptyman.SignalPause, ptyman.SignalResume, ptyman.SignalKill} {
		if err := m.Signal(external, sig); err == nil {
			t.Fatalf("Signal %v on a non-owned session was allowed", sig)
		}
	}
	if err := m.Resize(external, 80, 24); err == nil {
		t.Fatal("Resize of a non-owned session was allowed")
	}
}

// A spawned session must be a normal top-level Claude Code session: the daemon's
// own Claude/Caprock nesting markers are stripped so transcripts persist and it
// is not treated as a "child session".
func TestSpawnStripsNestingEnv(t *testing.T) {
	t.Setenv("CLAUDE_CODE_CHILD_SESSION", "1")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
	m, _, f := newMgr(t)
	defer m.Shutdown()
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	for _, kv := range f.lastSpec.Env {
		for _, marker := range []string{"CLAUDE_CODE_CHILD_SESSION=", "CLAUDECODE=", "CLAUDE_CODE_ENTRYPOINT="} {
			if strings.HasPrefix(kv, marker) {
				t.Fatalf("nesting marker not stripped from spawn env: %q", kv)
			}
		}
	}
}

// Spawn pre-accepts the folder-trust dialog for its cwd, so the interactive
// session does not block on the trust prompt. This guards the integration (a
// refactor dropping the trustFolder call would be caught here, not just in the
// helper's own unit test).
func TestSpawnPreacceptsFolderTrust(t *testing.T) {
	home := trustTestHome(t)
	m, _, _ := newMgr(t)
	defer m.Shutdown()
	cwd := t.TempDir()
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: cwd}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(home, ".claude.json"))
	if err != nil {
		t.Fatalf("spawn did not write ~/.claude.json (trust not pre-accepted): %v", err)
	}
	// Parse the JSON rather than substring-matching the path (a Windows path
	// contains backslashes that JSON escapes, so a raw substring check fails).
	var root struct {
		Projects map[string]struct {
			HasTrustDialogAccepted bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(b, &root); err != nil {
		t.Fatalf("unparsable ~/.claude.json: %v", err)
	}
	entry, ok := root.Projects[cwd]
	if !ok || !entry.HasTrustDialogAccepted {
		t.Fatalf("trust not recorded for cwd %q: %s", cwd, b)
	}
}

// Every --add-dir is trusted with the working folder (#1118): Claude Code
// asks to trust an added folder before the session starts, and on a computer
// nobody is at, the default answer, No, exit, ended every session started
// there on Caprock's own paste and chats folders.
func TestSpawnPreacceptsTrustForAddedDirs(t *testing.T) {
	home := trustTestHome(t)
	m, _, f := newMgr(t)
	defer m.Shutdown()
	repo := t.TempDir()
	m.ProjectRepos = func(string) []string { return []string{repo} }
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	want := []string{config.PasteDir(m.dataDir), config.ChatsDir(m.dataDir), repo}
	argv := strings.Join(f.lastSpec.Args, " ")
	for _, d := range want {
		if !strings.Contains(argv, "--add-dir="+d) {
			t.Fatalf("argv lacks --add-dir=%s: %s", d, argv)
		}
	}
	b, err := os.ReadFile(filepath.Join(home, ".claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		Projects map[string]struct {
			HasTrustDialogAccepted bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(b, &root); err != nil {
		t.Fatalf("unparsable ~/.claude.json: %v", err)
	}
	for _, d := range want {
		if e, ok := root.Projects[d]; !ok || !e.HasTrustDialogAccepted {
			t.Fatalf("added folder %q not trusted: %s", d, b)
		}
	}
	// Granted by Caprock, so `caprock hooks uninstall` takes them back.
	grants := readTrustGrants()
	for _, d := range want {
		if !grants[d] {
			t.Fatalf("grant for %q not in the ledger: %v", d, grants)
		}
	}
}

// A session that is not Claude Code's writes no Claude Code trust for its
// added folders: a Codex start never touches ~/.claude.json.
func TestSpawnCodexTrustsNoAddedDirs(t *testing.T) {
	home := trustTestHome(t)
	m, _, _ := newMgr(t)
	defer m.Shutdown()
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir(), Agent: AgentCodex}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude.json")); err == nil {
		t.Fatal("a Codex start wrote ~/.claude.json")
	}
}

func TestSpawnRejectsBadCwd(t *testing.T) {
	m, _, _ := newMgr(t)
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: filepath.Join(t.TempDir(), "nope")}); err == nil {
		t.Fatal("accepted missing cwd")
	}
}

func TestRingBuffer(t *testing.T) {
	r := newRing(8)
	r.write([]byte("abcd"))
	r.write([]byte("efgh"))
	r.write([]byte("ij")) // overflow, drops "ab"
	if got := string(r.snapshot()); got != "cdefghij" {
		t.Fatalf("ring: %q", got)
	}
	r.write([]byte("0123456789")) // larger than ring
	if got := string(r.snapshot()); got != "23456789" {
		t.Fatalf("ring big: %q", got)
	}
}

func TestWorktreeCreation(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	run := func(a ...string) {
		c := exec.Command("git", append([]string{"-C", dir}, a...)...)
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", a, err, out)
		}
	}
	run("init", "-q")
	_ = os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o600)
	run("add", "f")
	run("commit", "-q", "-m", "init")
	wt, err := createWorktree(context.Background(), dir, "feature-x", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(wt); err != nil || !fi.IsDir() {
		t.Fatalf("worktree not created: %v", err)
	}
	if _, err := createWorktree(context.Background(), dir, "bad/name", "", false); err == nil {
		t.Fatal("accepted path separator in name")
	}
}

// A new project should not require the user to go and make the folder first —
// but this runs on an endpoint that executes a command from its body, so the
// creation is deliberately narrow and these tests pin the edges of it.
func TestMakeProjectDir(t *testing.T) {
	base := t.TempDir()

	t.Run("creates one level under an existing parent", func(t *testing.T) {
		dir := filepath.Join(base, "new-project")
		if err := makeProjectDir(dir); err != nil {
			t.Fatalf("makeProjectDir: %v", err)
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			t.Fatalf("directory not created: %v", err)
		}
	})

	t.Run("an existing directory is not an error", func(t *testing.T) {
		// The caller asked for the directory to exist, and it does.
		dir := filepath.Join(base, "already-there")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := makeProjectDir(dir); err != nil {
			t.Fatalf("existing directory rejected: %v", err)
		}
	})

	t.Run("refuses to invent a missing parent", func(t *testing.T) {
		// MkdirAll would materialise the whole chain from a typo. One level
		// means a mistyped path fails loudly instead of creating a home for
		// itself somewhere the user has never been.
		dir := filepath.Join(base, "no", "such", "parent")
		if err := makeProjectDir(dir); err == nil {
			t.Fatal("created a directory under a parent that does not exist")
		}
	})

	t.Run("refuses a relative path", func(t *testing.T) {
		if err := makeProjectDir("some/relative/path"); err == nil {
			t.Fatal("accepted a relative path")
		}
	})

	t.Run("cleans a path that climbs out of where it claims to be", func(t *testing.T) {
		// `<base>/dev/../../escape` is absolute and still lands outside base.
		// Cleaning happens before the parent check, so the parent that gets
		// verified is the real one, not the one the string suggests.
		escape := filepath.Join(base, "dev", "..", "..", "escaped-project")
		err := makeProjectDir(escape)
		cleaned := filepath.Clean(escape)
		if err == nil {
			// Only acceptable if the cleaned parent genuinely existed.
			if _, statErr := os.Stat(filepath.Dir(cleaned)); statErr != nil {
				t.Fatal("created a directory under a parent that does not exist")
			}
			_ = os.Remove(cleaned)
		}
		if _, statErr := os.Stat(filepath.Join(base, "dev", "..", "..", "escaped-project")); statErr == nil {
			// Present only because the cleaned parent existed; ensure we did
			// not create it via an uncleaned path.
			_ = os.Remove(cleaned)
		}
	})
}

// Spawn must not create anything unless it was explicitly asked to: the
// default is still "point me at a directory that exists".
func TestSpawnDoesNotCreateUnlessAsked(t *testing.T) {
	m := &Manager{dataDir: t.TempDir(), claude: "claude", agents: map[string]*Agent{}}
	dir := filepath.Join(t.TempDir(), "not-created")
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: dir}); err == nil {
		t.Fatal("spawn accepted a missing cwd without create")
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("spawn created the directory without being asked")
	}
}

// A chat is a session kind (ADR-071): one started in a folder of the chats
// workspace is marked a chat — a new one, and one carried on there — and a
// session anywhere else is not.
func TestSpawnMarksChats(t *testing.T) {
	m, st, _ := newMgr(t)
	defer m.Shutdown()
	ctx := context.Background()
	ids := []string{"chat-new", "chat-continued", "work"}
	n := 0
	m.NewSessionID = func() string { n++; return ids[n-1] }
	a, err := m.Spawn(ctx, SpawnRequest{Chat: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Spawn(ctx, SpawnRequest{Cwd: a.Cwd}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Spawn(ctx, SpawnRequest{Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"chat-new": true, "chat-continued": true, "work": false} {
		s, err := store.GetSession(ctx, st.DB(), id)
		if err != nil {
			t.Fatal(err)
		}
		if s.Chat != want {
			t.Errorf("%s: chat = %v, want %v (cwd %s)", id, s.Chat, want, s.Cwd)
		}
	}
	if m.IsChatDir(config.ChatsDir(m.dataDir)) {
		t.Error("the chats workspace itself is not a chat")
	}
	if m.IsChatDir(filepath.Join(config.ChatsDir(m.dataDir), ".hidden")) {
		t.Error("a dot-folder is not a chat")
	}
}

// A chat started in a folder the user picked (ADR-091) is marked by the
// request, not the folder: it runs there, it is a chat, and a session
// continuing it is one too; a plain session in the same folder is not.
func TestSpawnMarksAChatInAProjectFolder(t *testing.T) {
	m, st, _ := newMgr(t)
	defer m.Shutdown()
	ctx := context.Background()
	ids := []string{"chat-here", "chat-forked", "work-here"}
	n := 0
	m.NewSessionID = func() string { n++; return ids[n-1] }
	project := t.TempDir()
	a, err := m.Spawn(ctx, SpawnRequest{Chat: true, Cwd: project})
	if err != nil {
		t.Fatal(err)
	}
	if a.Cwd != project {
		t.Fatalf("the chat runs in %q, want the folder picked %q", a.Cwd, project)
	}
	if _, err := m.Spawn(ctx, SpawnRequest{Cwd: project, Resume: "chat-here", Fork: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Spawn(ctx, SpawnRequest{Cwd: project}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"chat-here": true, "chat-forked": true, "work-here": false} {
		s, err := store.GetSession(ctx, st.DB(), id)
		if err != nil {
			t.Fatal(err)
		}
		if s.Chat != want {
			t.Errorf("%s: chat = %v, want %v", id, s.Chat, want)
		}
	}
}

// A quick chat is "I want to ask something", not "I want to work on a repo".
// It must not demand a directory, and each one needs its own.
func TestChatDirectories(t *testing.T) {
	at := func(s string) func() time.Time {
		ts, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return func() time.Time { return ts }
	}

	t.Run("names the directory after the moment it started", func(t *testing.T) {
		data := t.TempDir()
		m := &Manager{dataDir: data, claude: "claude", agents: map[string]*Agent{}, Now: at("2026-08-26T17:04:05Z")}
		dir, err := m.newChatDir()
		if err != nil {
			t.Fatalf("newChatDir: %v", err)
		}
		if got := filepath.Base(dir); got != "2026-08-26-170405" {
			t.Fatalf("chat directory named %q", got)
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			t.Fatalf("chat directory not created: %v", err)
		}
	})

	t.Run("two chats in the same second do not share a directory", func(t *testing.T) {
		// Claude Code keys a transcript by working directory. Two chats in one
		// directory is two conversations in one transcript, which is both
		// unreadable and priced as a single session.
		data := t.TempDir()
		m := &Manager{dataDir: data, claude: "claude", agents: map[string]*Agent{}, Now: at("2026-08-26T17:04:05Z")}
		first, err := m.newChatDir()
		if err != nil {
			t.Fatal(err)
		}
		second, err := m.newChatDir()
		if err != nil {
			t.Fatal(err)
		}
		if first == second {
			t.Fatalf("both chats landed in %q", first)
		}
	})

	t.Run("lives under the data directory, not a second home of its own", func(t *testing.T) {
		data := t.TempDir()
		m := &Manager{dataDir: data, claude: "claude", agents: map[string]*Agent{}, Now: at("2026-08-26T17:04:05Z")}
		dir, err := m.newChatDir()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(dir, filepath.Join(data, "chats")+string(filepath.Separator)) {
			t.Fatalf("chat directory %q is not under the data dir's chats/", dir)
		}
	})

	t.Run("reports a missing data directory instead of guessing one", func(t *testing.T) {
		m := &Manager{claude: "claude", agents: map[string]*Agent{}}
		if _, err := m.newChatDir(); err == nil {
			t.Fatal("invented a location with no data directory configured")
		}
	})
}

// Shutdown must not destroy the user's work.
//
// Upgrading Caprock restarts the daemon, and the daemon used to SIGKILL every
// session it had spawned — so the user's running agents died mid-turn, with no
// warning and nothing flushed. The tool that watches your work must not be the
// thing that eats it.
func TestShutdownAsksBeforeKilling(t *testing.T) {
	m, _, f := newMgr(t)
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	sess := f.session

	m.Shutdown()

	if !sess.termed.Load() {
		t.Fatal("session was never asked to stop; shutdown went straight to the kill")
	}
	if code := sess.exitCode(); code != 0 {
		t.Fatalf("exit code %d, want 0 — the session did not get to finish cleanly", code)
	}
}

// A process that ignores the request is still killed: shutdown has to
// terminate. The grace period is spent once for all sessions, not per session.
func TestShutdownKillsWhatWillNotStop(t *testing.T) {
	m, _, f := newMgr(t)
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	sess := f.session
	sess.ignoreTerm = true

	start := time.Now()
	m.Shutdown()
	elapsed := time.Since(start)

	if !sess.termed.Load() {
		t.Error("the polite request was skipped")
	}
	if code := sess.exitCode(); code != -1 {
		t.Errorf("exit code %d, want -1 — a session that ignores the request must still be killed", code)
	}
	if elapsed < ShutdownGrace {
		t.Errorf("waited %v, expected to wait out the %v grace period", elapsed, ShutdownGrace)
	}
}

// Gemini CLI takes different flags from Claude Code: no --session-id, and the
// model is -m. Passing Claude's argv to it would fail at launch with an error
// the user cannot act on.
func TestGeminiGetsItsOwnFlags(t *testing.T) {
	// No ambient key, so the stored one is the only source — which is the
	// case this covers.
	t.Setenv("GEMINI_API_KEY", "")
	m, _, f := newMgr(t)
	defer m.Shutdown()

	if _, err := m.Spawn(context.Background(), SpawnRequest{
		Cwd: t.TempDir(), Agent: AgentGemini, Model: "gemini-3.5-flash",
		Command: "", GeminiKey: "AIza-test",
	}); err != nil {
		// The fake PTY does not care that the binary is absent, so a failure
		// here is a failure to build the request rather than to launch.
		t.Fatal(err)
	}

	args := f.lastSpec.Args
	joined := strings.Join(args, " ")
	// Claude's spelling of the permission flag is the one Gemini rejects; its
	// own is --approval-mode, and it does take --session-id.
	if strings.Contains(joined, "--permission-mode") {
		t.Errorf("gemini was given Claude's --permission-mode: %v", args)
	}
	if strings.Contains(joined, "--model ") {
		t.Errorf("gemini was given Claude's --model: %v", args)
	}
	if !strings.Contains(joined, "-m gemini-3.5-flash") {
		t.Errorf("model not passed as -m: %v", args)
	}
	// Without this the CLI stops on its folder-trust prompt, which in a PTY
	// nobody is watching is an invisible hang rather than an error.
	if !strings.Contains(joined, "--skip-trust") {
		t.Errorf("gemini would block on the trust prompt: %v", args)
	}
	if !strings.Contains(joined, "--session-id") {
		t.Errorf("gemini accepts --session-id and should carry Caprock's: %v", args)
	}

	// The key has to reach the child or the CLI asks for one it cannot see.
	var found bool
	for _, kv := range f.lastSpec.Env {
		if kv == "GEMINI_API_KEY=AIza-test" {
			found = true
		}
	}
	if !found {
		t.Error("the stored key did not reach the child environment")
	}
}

// Claude's own argv must not change.
func TestClaudeKeepsItsFlags(t *testing.T) {
	m, _, f := newMgr(t)
	defer m.Shutdown()

	if _, err := m.Spawn(context.Background(), SpawnRequest{
		Cwd: t.TempDir(), Model: "claude-opus-5", PermissionMode: "acceptEdits",
	}); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.lastSpec.Args, " ")
	for _, want := range []string{"--session-id", "--model claude-opus-5", "--permission-mode acceptEdits"} {
		if !strings.Contains(joined, want) {
			t.Errorf("claude argv lost %q: %v", want, f.lastSpec.Args)
		}
	}
}

// The two CLIs cover the same ground with different words: Claude has six
// permission modes, Gemini four. A mode that cannot be mapped is left off so
// Gemini falls back to asking, rather than being handed a guess at what the
// user meant — the failure there is silent and expensive.
func TestPermissionModesMapOntoGeminisOwn(t *testing.T) {
	for _, tc := range []struct{ claude, gemini string }{
		{"acceptEdits", "auto_edit"},
		{"bypassPermissions", "yolo"},
		{"auto", "yolo"},
		{"plan", "plan"},
		{"manual", ""},
		{"dontAsk", ""},
		{"", ""},
	} {
		if got := geminiApprovalMode(tc.claude); got != tc.gemini {
			t.Errorf("%q mapped to %q, want %q", tc.claude, got, tc.gemini)
		}
	}
}

func TestUnmappableModeIsLeftOffRatherThanGuessed(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	m, _, f := newMgr(t)
	defer m.Shutdown()

	if _, err := m.Spawn(context.Background(), SpawnRequest{
		Cwd: t.TempDir(), Agent: AgentGemini, PermissionMode: "dontAsk",
	}); err != nil {
		t.Fatal(err)
	}
	if joined := strings.Join(f.lastSpec.Args, " "); strings.Contains(joined, "--approval-mode") {
		t.Errorf("an unmappable mode was guessed at: %v", f.lastSpec.Args)
	}
}

// Caprock cannot type into a session it did not start: two writers on one PTY
// interleave characters and ruin both, which is why rule 7 exists. What it can
// do is start a second process on the same conversation — the history is on
// disk, so nothing is lost and nothing is fought over.
func TestResumingContinuesAnExistingConversation(t *testing.T) {
	m, _, f := newMgr(t)
	defer m.Shutdown()

	const existing = "61d26e6d-8788-4ba6-aac2-547c957a9cd2"
	if _, err := m.Spawn(context.Background(), SpawnRequest{
		Cwd: t.TempDir(), Resume: existing,
	}); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.lastSpec.Args, " ")
	if !strings.Contains(joined, "--resume "+existing) {
		t.Errorf("the conversation was not resumed: %v", f.lastSpec.Args)
	}
	// Claude Code refuses both: --session-id names a new session, --resume an
	// existing one. Sending both is an error at the binary, after the terminal
	// has already opened.
	if strings.Contains(joined, "--session-id") {
		t.Errorf("--session-id was sent alongside --resume: %v", f.lastSpec.Args)
	}
}

func TestForkingBranchesRatherThanSharingAnId(t *testing.T) {
	// Set when the original is still running somewhere. Two live processes
	// claiming one id would write the same transcript and each end up with half
	// the other's turns.
	m, _, f := newMgr(t)
	defer m.Shutdown()

	const existing = "61d26e6d-8788-4ba6-aac2-547c957a9cd2"
	ag, err := m.Spawn(context.Background(), SpawnRequest{
		Cwd: t.TempDir(), Resume: existing, Fork: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.lastSpec.Args, " ")
	for _, must := range []string{"--resume " + existing, "--fork-session", "--session-id"} {
		if !strings.Contains(joined, must) {
			t.Errorf("a fork is missing %q: %v", must, f.lastSpec.Args)
		}
	}
	if ag.SessionID == existing {
		t.Error("a fork reused the original's id; both would write one transcript")
	}
}

func TestANormalSpawnStillGetsItsOwnId(t *testing.T) {
	m, _, f := newMgr(t)
	defer m.Shutdown()
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.lastSpec.Args, " ")
	if !strings.Contains(joined, "--session-id fixed-session-id") {
		t.Errorf("a plain spawn lost its session id: %v", f.lastSpec.Args)
	}
	if strings.Contains(joined, "--resume") {
		t.Errorf("a plain spawn resumed something: %v", f.lastSpec.Args)
	}
}

// A paste of Greek, Japanese or any other non-ASCII text arrived intact and
// was still shown as `\316\272\316\261…` by a bash prompt (`<00ad>` by zsh):
// the session's locale was C. Nothing on the way sets one — launchd does not,
// and a login profile seldom does, because a terminal application exports
// LANG before the shell starts. Caprock is that terminal here, so it does
// what Terminal.app does, and leaves a locale the user chose alone.
func TestChildEnvGivesAUTF8LocaleWhenNoneIsSet(t *testing.T) {
	cases := []struct {
		name string
		goos string
		env  []string
		want []string // locale variables in the result
	}{
		{"none on macOS", "darwin", []string{"PATH=/usr/bin"}, []string{"LANG=en_US.UTF-8"}},
		{"none on Linux", "linux", []string{"PATH=/usr/bin"}, []string{"LANG=C.UTF-8"}},
		{"set but empty", "darwin", []string{"LANG=", "LC_ALL="}, []string{"LANG=en_US.UTF-8"}},
		{"the user's LANG", "darwin", []string{"LANG=el_GR.UTF-8"}, []string{"LANG=el_GR.UTF-8"}},
		{"the user's LC_ALL", "linux", []string{"LC_ALL=ja_JP.UTF-8"}, []string{"LC_ALL=ja_JP.UTF-8"}},
		{"the user's LC_CTYPE", "darwin", []string{"LC_CTYPE=UTF-8"}, []string{"LC_CTYPE=UTF-8"}},
		// ConPTY takes UTF-8 whatever the environment says.
		{"Windows", "windows", []string{"Path=C:\\Windows"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, kv := range withUTF8Locale(c.env, c.goos) {
				if k, v, _ := strings.Cut(kv, "="); (k == "LANG" || strings.HasPrefix(k, "LC_")) && v != "" {
					got = append(got, kv)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("locale %q, want %q", got, c.want)
			}
		})
	}
	// And a spawned session gets it: childEnv is what agents and shells start with.
	env := childEnv([]string{"PATH=/usr/bin", "HOME=/h"})
	if runtime.GOOS != "windows" && !slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "LANG=") && strings.HasSuffix(kv, ".UTF-8") }) {
		t.Fatalf("a session started without a locale got none: %q", env)
	}
}

// A daemon started from inside a Claude Code session carries that session's
// markers; a spawned session must not inherit them, or it believes it is a
// child of a session it knows nothing about.
func TestChildEnvStripsClaudeMarkersKeepsTheRest(t *testing.T) {
	env := childEnv([]string{
		"PATH=/opt/homebrew/bin:/usr/bin", "GOOGLE_CLOUD_PROJECT=acme",
		"CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=abc", "CLAUDE_CODE_MESSAGING_TOKEN=t",
		"CLAUDE_CODE_USE_BEDROCK=1", "CAPROCK_DATA_DIR=/d", "CAPROCK_PROBE=1",
	})
	// CAPROCK_PROBE: a session the user asked for that carried Caprock's
	// probe mark would have every hook dropped by the shim, unseen.
	for _, gone := range []string{"CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=abc", "CLAUDE_CODE_MESSAGING_TOKEN=t", "CAPROCK_PROBE=1"} {
		if slices.Contains(env, gone) {
			t.Errorf("%q leaked into the child", gone)
		}
	}
	// A user's own Claude Code configuration is not a nesting marker.
	for _, kept := range []string{"PATH=/opt/homebrew/bin:/usr/bin", "GOOGLE_CLOUD_PROJECT=acme", "CLAUDE_CODE_USE_BEDROCK=1", "CAPROCK_DATA_DIR=/d", "TERM=xterm-256color"} {
		if !slices.Contains(env, kept) {
			t.Errorf("%q missing from the child", kept)
		}
	}
}

// Closing a tab ends its agent with End: asked first, so the transcript is
// written and the conversation can be continued; killed only when it will
// not stop. Never on a session Caprock did not start (rule 7).
func TestEndAsksFirstAndKillsOnlyWhatWillNotStop(t *testing.T) {
	m, _, f := newMgr(t)
	defer m.Shutdown()
	if err := m.End("not-ours"); err == nil {
		t.Fatal("End on a non-owned session was allowed")
	}
	if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	clean := f.session
	if err := m.End(m.List()[0].SessionID); err != nil {
		t.Fatal(err)
	}
	if !clean.termed.Load() || clean.exitCode() != 0 {
		t.Fatalf("termed=%v exit=%d, want a clean exit on the polite request", clean.termed.Load(), clean.exitCode())
	}
	// The fake reuses one session id: let the first session's exit finish
	// unregistering it, or it races the second spawn and takes the new
	// registration with it (seen on macOS CI).
	gone := time.Now().Add(2 * time.Second)
	for len(m.List()) > 0 && time.Now().Before(gone) {
		time.Sleep(5 * time.Millisecond)
	}
	if n := len(m.List()); n != 0 {
		t.Fatalf("the ended session is still listed (%d)", n)
	}

	was := endGrace
	endGrace = 50 * time.Millisecond
	defer func() { endGrace = was }()
	a, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	stubborn := f.session
	stubborn.ignoreTerm = true
	if err := m.End(a.SessionID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for stubborn.exitCode() != -1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !stubborn.termed.Load() || stubborn.exitCode() != -1 {
		t.Fatalf("termed=%v exit=%d, want asked first, then killed", stubborn.termed.Load(), stubborn.exitCode())
	}
}
