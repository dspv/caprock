package api

import (
	"context"
	"net"
	"net/http"
	"strings"

	"github.com/dspv/caprock/internal/lan"
	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/remote"
)

// Who is allowed in, and from where.
//
// Bound to loopback alone, the answer was "anything that can open a socket to
// this machine", and that was the whole security model: to reach the daemon you
// had to already be on the machine. LAN access breaks that premise — every
// device on the network can now open the socket — so the premise has to be
// replaced rather than stretched.
//
// The replacement is one rule: **a request that did not come from this machine
// must carry a device token.** Loopback keeps working exactly as before, so
// nothing about the local experience changes and no existing client needs a
// token. Loopback means this machine's own clients: a request a proxy or tunnel
// on the machine relays onto loopback counts as from the network (isLocal).
// A request from the network is a stranger until it proves otherwise,
// and it proves it with a token issued in exchange for a code the owner read
// off their own screen.
//
// Three things are deliberately reachable without a token, and only three:
//
//   - the pairing endpoint itself, or there would be no way in;
//   - the dashboard's own files, so the page that asks for the code can load;
//   - nothing else. Not the session list, not costs, not the event stream.
//
// And a token makes a device a reader, not the owner: past the gate, a paired
// device may make only the reads listed in pairedDeviceRoutes, and anything
// else is 403 (ADR-029). The owner can make one device a controller, on the
// machine (ADR-034); a controller may also make the requests in
// controllerRoutes — start, type into, answer and stop sessions. Every change
// to settings, tasks or pairing stays on the machine whatever the role.
//
// The failure is 401 with a JSON body rather than a redirect: the caller is
// usually fetch(), and a redirect to an HTML page turns "you are not paired"
// into a parse error three frames later.

// deviceToken is the header a paired device sends. A header rather than a
// cookie: a cookie rides along on requests the user did not make, which is the
// property that makes CSRF possible, and this API runs commands.
const deviceTokenHeader = "X-Caprock-Device"

// isLocal reports whether the request came from this machine: over loopback,
// and not relayed from somewhere else by a proxy or tunnel running on it.
//
// RemoteAddr is the kernel's view of the peer and cannot be set by the caller —
// unlike X-Forwarded-For, which is a claim. But the kernel only names the last
// hop. cloudflared, ngrok, Caddy, `tailscale serve` or an `ssh -R` on the Mac
// all connect from 127.0.0.1 on behalf of somebody else, and believing the
// kernel alone handed that somebody the owner's rights with no token. So a
// loopback request is the owner's only while it looks like one (forwarded).
func isLocal(r *http.Request) bool {
	return fromLoopback(r) && !forwarded(r)
}

// fromLoopback reports whether the kernel saw the peer on a loopback address.
func fromLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Headers a proxy or tunnel adds and no client of ours sends. Their values are
// claims and are never read; their presence is the signal. Canonical form, as
// net/http stores them.
var (
	proxyHeaders = map[string]bool{
		"Forwarded":      true,
		"Via":            true,
		"X-Real-Ip":      true,
		"True-Client-Ip": true,
	}
	proxyHeaderPrefixes = []string{
		"X-Forwarded-", // -For, -Host, -Proto, -Port, … (Caddy, nginx, ngrok, tailscale serve)
		"Cf-",          // Cf-Connecting-Ip, Cf-Ray, … (cloudflared)
		"Tailscale-",   // Tailscale-User-Login, … (tailscale serve)
		"Ngrok-",
		"X-Ngrok-",
	}
)

// forwarded reports whether a request carries the marks of having been relayed:
// a proxy header, or a Host that does not name this machine.
//
// The Host test catches what adds no header — `ssh -R`, `tailscale serve
// --tcp`, a TCP tunnel — because the visitor addressed the relay, not us. Only
// the hostname is compared: `ssh -L 8080:127.0.0.1:22776` sends
// localhost:8080 and is the owner, and a relay that rewrites Host could write
// our port as easily. Every client of ours (the CLI, the shim, the statusline,
// the dashboard, Vite's dev proxy) addresses 127.0.0.1 or localhost. An empty
// Host is refused too: HTTP/1.0 allows it and no client of ours sends one.
//
// A relay set up to strip every one of these and rewrite Host to localhost is
// indistinguishable from a local client; only the owner can configure that.
func forwarded(r *http.Request) bool {
	if !isLoopbackHost(r.Host) {
		return true
	}
	for name := range r.Header {
		if proxyHeaders[name] {
			return true
		}
		for _, p := range proxyHeaderPrefixes {
			if strings.HasPrefix(name, p) {
				return true
			}
		}
	}
	return false
}

// remoteVia is the mark internal/remote puts on every request the relay
// channel replays onto loopback (ADR-058); see remote.viaHeader.
const remoteVia = "caprock-remote"

// transportOf is how a request from a device reached the machine:
// pairing.ViaRelay for the relay channel, pairing.ViaTailscale or
// pairing.ViaLAN for the network listener by the peer's address, and "" for
// anything that cannot be told apart (a tunnel of the owner's own on
// loopback). A label for the owner's list, never a reason to let anything in:
// the gate decides that from the token alone.
func transportOf(r *http.Request) string {
	if fromLoopback(r) {
		for _, v := range r.Header.Values("Via") {
			if strings.Contains(v, remoteVia) {
				return pairing.ViaRelay
			}
		}
		return ""
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return ""
	}
	if lan.Tunnelled(ip) {
		return pairing.ViaTailscale
	}
	return pairing.ViaLAN
}

// openToUnpairedDevices reports whether a path may be served to a device that
// has not paired yet — the pairing endpoint, and the files of the page that
// calls it.
func openToUnpairedDevices(path string) bool {
	switch {
	case path == "/v1/pair":
		return true
	case strings.HasPrefix(path, "/x/"):
		// A private module's pages (ADR-076): the key holder's own files, for
		// a controller alone (deviceMay), so never to a stranger.
		return false
	case strings.HasPrefix(path, "/v1/"):
		// Every other API path is closed. Listed this way round on purpose: a
		// new endpoint is private until someone decides otherwise, rather than
		// public until someone remembers.
		return false
	default:
		// The dashboard's own assets. They contain no data — the figures all
		// arrive over /v1 — and without them the pairing screen cannot render.
		return true
	}
}

// allowRequest decides whether to serve r, and returns the reason when not.
func (s *Server) allowRequest(r *http.Request) (ok bool, reason string) {
	status, reason, _ := s.gateDevice(r)
	return status == 0, reason
}

// gate is allowRequest with the status to refuse with: 0 to serve, 401 for a
// device that has not proved itself, 403 for a paired device asking for more
// than its role allows.
func (s *Server) gate(r *http.Request) (status int, reason string) {
	status, reason, _ = s.gateDevice(r)
	return status, reason
}

// The two refusals a paired device can get, said so the person holding it
// knows what to do next. A viewer is told where control is granted; a
// controller asking for something only the machine does is told so.
const (
	viewerRefusal     = "this device can read Caprock, not control it"
	controllerRefusal = "this is done on the machine Caprock runs on"
	// pendingRefusal is a computer the owner has not allowed yet (ADR-067).
	pendingRefusal = "this computer is waiting to be allowed on the machine Caprock runs on"
	// personRefusal is a person linked for Talks asking for anything but
	// delivering to a Talk (ADR-110).
	personRefusal = "a Talks link delivers Talk messages and nothing else"
)

// gateDevice is gate, plus the device that is asking when the request came
// from one. The device is a copy taken at the moment of the check (see
// pairing.Store.Check), and nil for loopback and for a daemon with network
// access off.
func (s *Server) gateDevice(r *http.Request) (status int, reason string, dev *pairing.Device) {
	if isLocal(r) {
		return 0, "", nil
	}
	// Not local, and LAN access was never turned on: there is no listener on
	// any other address, so this cannot be a request off the network. It is a
	// test's synthetic RemoteAddr, or a caller reaching loopback by a route the
	// kernel labels differently. Behave exactly as before the feature existed —
	// a gate that changes what happens when it is switched off is a gate nobody
	// can reason about.
	//
	// Except a request relayed onto loopback by a proxy or tunnel on this
	// machine: that one did come off the network, through a listener that is
	// not ours, and with network access off there is no device it could be.
	ps, _ := s.lanState()
	relayed := fromLoopback(r)
	if ps == nil && !relayed {
		return 0, "", nil
	}
	if openToUnpairedDevices(r.URL.Path) {
		return 0, "", nil
	}
	tok := deviceTokenOf(r)
	if tok == "" || ps == nil {
		return http.StatusUnauthorized, "this device is not paired with Caprock", nil
	}
	dev, moved, err := ps.CheckVia(tok, transportOf(r))
	if moved {
		// A device that reached the machine a new way: the owner's list says
		// "Wi-Fi only" or "Anywhere" from this, so it is kept across restarts.
		// Rare (a pairing, a phone that re-paired through the relay), unlike
		// LastSeen, which is not saved per request.
		s.saveDevices()
	}
	if err != nil {
		// One message for an unknown token and a revoked one. Telling them
		// apart tells a stranger which of their guesses was once real.
		return http.StatusUnauthorized, "this device is not paired with Caprock", nil
	}
	if dev.Kind == pairing.KindMachine || dev.Kind == pairing.KindPerson {
		// A computer's token — and a person's, bound from the start (ADR-110) — is held to the key its channel proved
		// (remote.KindProve, ADR-067 Phase 4): bound on the first request
		// that carries a proof, refused from then on any channel that proved
		// another key or none, so a token copied off that computer reaches
		// nothing from anywhere else.
		ok, bound := ps.HoldKey(tok, remote.PeerKey(r))
		if bound {
			s.saveDevices()
		}
		if !ok {
			return http.StatusUnauthorized, "this computer's token is bound to another key", nil
		}
	}
	if dev.Pending {
		// A computer that redeemed a code and waits for the owner's Allow
		// (ADR-067): nothing is read before the owner has seen its name. It
		// may ask where it stands, and withdraw.
		if r.URL.Path == "/v1/pair/me" && (r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodDelete) {
			return 0, "", dev
		}
		return http.StatusForbidden, pendingRefusal, dev
	}
	if dev.Kind == pairing.KindPerson {
		if s.personMay(r) {
			return 0, "", dev
		}
		return http.StatusForbidden, personRefusal, dev
	}
	switch s.deviceMay(r, dev) {
	case mayServe:
		return 0, "", dev
	case mayIfController:
		return http.StatusForbidden, viewerRefusal, dev
	default:
		if dev.Role == pairing.RoleController {
			return http.StatusForbidden, controllerRefusal, dev
		}
		return http.StatusForbidden, viewerRefusal, dev
	}
}

// What a paired device may do, named one route at a time.
//
// ADR-029: a tablet is somewhere to read figures, not a second control room.
// The token proves which device is asking; it does not make that device the
// owner. Until this list existed the token was the whole check, so a paired
// phone could start a command (POST /v1/agents), type into a session, kill
// one, change settings, approve a task or start the orchestrator — everything
// the laptop's own dashboard can do.
//
// An allowlist of method and route, not a denylist: a route added next year is
// closed to the tablet until someone decides it is a read and names it here.
// Matched against the pattern the router itself dispatches to, so
// `/v1/sessions/{id}` covers every id and nothing else, and a HEAD reaches a
// GET route the way the router does.
//
// Deliberately absent although they are GETs:
//
//   - /v1/agents/{id}/term — a WebSocket that writes every frame it receives
//     into the session's terminal. Its method says read; it is a keyboard.
//     A controller has it (controllerRoutes).
//   - /v1/browse — a directory listing of this machine, there for the folder
//     picker. A controller has it, rooted inside home (controllerRoutes).
//   - /v1/recent-dirs — the projects a controller picks from, and nothing a
//     viewer needs.
//   - /v1/pair/state — pairing is managed from the machine, and its handler
//     refuses the network anyway.
var pairedDeviceRoutes = map[string]bool{
	// Talks (ADR-110): the owner's phone reads its Talks, live, and the
	// people it can start one with. Inviting, accepting, Remove and
	// Settings → Talks stay on the machine.
	"GET /v1/talks":                           true,
	"GET /v1/talks/{id}":                      true,
	"GET /v1/talks/people":                    true,
	"GET /v1/sessions":                        true,
	"GET /v1/sessions/{id}":                   true,
	"GET /v1/sessions/{id}/events":            true,
	"GET /v1/sessions/{id}/subagents":         true,
	"GET /v1/sessions/{id}/subagents/{agent}": true,
	"GET /v1/sessions/{id}/codex-runs":        true,
	"GET /v1/sessions/{id}/calls":             true,
	"GET /v1/sessions/{id}/visual":            true, // a page an Orca agent showed in its reply
	"GET /v1/sessions/{id}/notes":             true,
	"GET /v1/sessions/{id}/todos":             true,
	"GET /v1/sessions/{id}/diff":              true,
	"GET /v1/notes":                           true,
	"GET /v1/stats/summary":                   true,
	"GET /v1/stats/limits":                    true, // the plan windows alone: the phone home's Limits line
	"GET /v1/plan-share":                      true, // the rates behind the plan figures beside a cost
	"GET /v1/stats/daily":                     true,
	"GET /v1/stats/trends":                    true,
	"GET /v1/window-stop":                     true,
	"GET /v1/events":                          true,
	"GET /v1/history":                         true,
	"GET /v1/status":                          true,
	"GET /v1/storage":                         true, // sizes only; the data dir is already in /v1/status
	"GET /v1/resources":                       true, // CPU and memory of the session trees and of Caprock; the reap is machine-only
	"GET /v1/resources/history":               true, // the meter's last hour, the same figures over time
	"GET /v1/footprint":                       true, // what Caprock costs this machine; a read, like /v1/resources
	"GET /v1/system/memory":                   true, // how full the machine is; without the other apps' names (handleSystemMemory)
	"GET /v1/update":                          true,
	"GET /v1/settings":                        true, // without the licence key; see handleGetSettings
	"GET /v1/premium":                         true,
	"GET /v1/gemini":                          true,
	"GET /v1/pricing":                         true,
	"GET /v1/live":                            true,
	"GET /v1/tasks":                           true,
	"GET /v1/tasks/{id}":                      true,
	"GET /v1/approvals":                       true,
	"GET /v1/statusline/{id}":                 true,
	"GET /v1/pair/me":                         true, // which role this device holds, so its screens draw the right controls
	"GET /v1/computers/mine":                  true, // the user's other computers, for a phone ticked to reach them; its handler tells any other only a count
	"GET /v1/folder-labels":                   true, // Work / Personal tags on the Chats list (ADR-091)
	"GET /v1/glance":                          true, // Now's At a glance
	"GET /v1/week":                            true, // the Week screen
	"GET /v1/week/progress":                   true, // how far that count is
	"GET /v1/tools/drill":                     true, // the tool drill-down, whole (free since 2026-11-27)
	"GET /v1/saved-prompts":                   true, // the phone's chips (ADR-051); changing them is the machine's
	"GET /v1/attempts/{group}":                true, // Compare attempts (ADR-052): what each changed and cost, a read
	"GET /v1/tabs":                            true, // the computer's open tabs in order: the phone home's Continue mirrors them
	"GET /v1/inbox":                           true, // what was saved for later, from the phone or the machine
	"GET /v1/inbox/{id}/files/{n}":            true, // an Inbox item's image, for its thumbnail
	"GET /v1/brain":                           true, // Second Brain's graph (ADR-063); writing it is the machine's
	"GET /v1/brain/status":                    true,
	"GET /v1/brain/handoff":                   true,
	"GET /v1/brain/spend":                     true, // what the reads spent, per day and project
	"GET /v1/brain/decisions":                 true,
	"GET /v1/brain/dictation":                 true, // the names the phone's dictation expects; a read
	"GET /v1/brain/conflicts":                 true, // conflicting decisions; resolving them is the machine's
	"GET /v1/brain/nodes/{id}":                true,
	// Hand-overs waiting for the owner, and one by number (ADR-127): the
	// card the phone answers. Approving is a controller's, below.
	"GET /v1/handovers":      true,
	"GET /v1/handovers/{id}": true,

	// The permission prompt an owned session waits on (ADR-035); the live
	// socket already carries it to a viewer.
	"GET /v1/agents/{id}/permission": true,
	// A session's permission mode, as its chip shows it (ADR-054).
	"GET /v1/sessions/{id}/permission-mode": true,
	// The messages waiting for an owned session's turn to end (ADR-053);
	// the live socket carries every change to a viewer too.
	"GET /v1/agents/{id}/queue": true,
	// A session's last compaction and what compactions here keep (ADR-085),
	// as the cockpit's Context shows them; a read.
	"GET /v1/sessions/{id}/compaction": true,
	// What a period's compactions cost and saved, estimated, as Cost and
	// Week show it; a read.
	"GET /v1/stats/compactions": true,
	// The Queue view: the queues of every owned session with their rough
	// estimates and the turns finished lately — the same reads, together.
	"GET /v1/queue": true,
	// The Work board (ADR-064): the same reads across every live session,
	// plus the release state the clone holds locally; nothing on it writes.
	"GET /v1/work": true,
	// The Jarvis digest (ADR-094): the same reads as the session list and
	// the Work board, folded into one answer; nothing on it writes.
	"GET /v1/jarvis": true,
	// The Pipeline's agent figures: what an hour of agent work costs and
	// how many agents worked, per repository; read-only.
	"GET /v1/pipeline/agents": true,
	// The Pipeline's one answer — the repository's pull requests and its
	// figures — which the phone's Releases section draws its bars from
	// (04-ui.md § The phone home). Composed from the GitHub reads the daemon
	// keeps, with the daemon's own token; nothing on it writes.
	"GET /v1/sessions/{id}/ci/stats": true,
	// A session's pull requests with their checks, one pull request's runs
	// and jobs, and a failed job's log: what the phone's Fix CI reads to
	// find the failure and send it with its log (04-ui.md § The phone
	// home, *Fix CI from the phone*). The same GitHub reads the daemon
	// keeps, with its own token; nothing on them writes.
	"GET /v1/sessions/{id}/prs":               true,
	"GET /v1/sessions/{id}/ci":                true,
	"GET /v1/sessions/{id}/ci/jobs/{job}/log": true,
	// The chat field's pickers: the session's slash commands (names and
	// descriptions from its .claude folders) and its folder's file list,
	// as a project's file list is a read.
	"GET /v1/sessions/{id}/commands": true,
	"GET /v1/sessions/{id}/files":    true,
	// The session's MCP servers and connectors with their state (#1345):
	// names and states from `claude mcp list`, never a command or URL. It
	// runs that command, at most once a minute per folder unless refresh=1.
	"GET /v1/sessions/{id}/mcp": true,

	// Chats (ADR-071): the list, and the files a chat wrote in its own
	// folder, for its viewer. A chat is a session, and its session is a
	// read; the files are served under a sandboxing policy (chats.go).
	"GET /v1/chats":            true,
	"GET /v1/chats/{id}/files": true,
	"GET /v1/chats/{id}/file":  true,

	// The projects list, a project's worktrees and the clones in flight
	// (WP-05, WP-08): what the sidebar shows, as the session list is.
	"GET /v1/projects":                true,
	"GET /v1/projects/ops":            true,
	"GET /v1/projects/{id}/worktrees": true,
	// Now's Repos section: counts from git and from GitHub answers already kept.
	"GET /v1/repos/activity": true,
	// Now's CI/CD section: the kept GitHub reads the PRs & CI tab makes.
	"GET /v1/repos/ci": true,
	// The Pipeline's repository picker: which folders are on GitHub, from git.
	"GET /v1/repos/remotes": true,
	// A multi-repo project's repositories with their branches (ADR-055).
	"GET /v1/projects/{id}/repos": true,

	// A worktree's status and one file's diff (the Changes view), as a
	// session's diff is a read.
	"GET /v1/projects/{id}/changes":      true,
	"GET /v1/projects/{id}/changes/diff": true,

	// One file of a project and the list of them (the app's file tab):
	// what a session's diff already shows, read whole. Never a write.
	"GET /v1/projects/{id}/file":  true,
	"GET /v1/projects/{id}/files": true,
	// A picture a Markdown file shows, from the same folder, by the same rules.
	"GET /v1/projects/{id}/image": true,
	// The Files tab's reads (ADR-089): a folder's names, how it differs
	// between two worktrees, a file's diff across them. Read-only on every
	// device; its copy, move, mkdir and trash are never listed anywhere.
	"GET /v1/projects/{id}/fs/list":    true,
	"GET /v1/projects/{id}/fs/compare": true,
	"GET /v1/projects/{id}/fs/changed": true,
	"GET /v1/projects/{id}/fs/diff":    true,

	// GitHub (WP-19): the connection's state (never the token), the clone
	// picker's lists, and each worktree's pull request with its checks and
	// reviews; and New agent's list of a project's open issues and pull
	// requests. The daemon makes the calls; the token never leaves it.
	"GET /v1/github":                     true,
	"GET /v1/github/owners":              true,
	"GET /v1/github/repos":               true,
	"GET /v1/github/prs":                 true,
	"GET /v1/projects/{id}/github":       true,
	"GET /v1/projects/{id}/github/items": true,
}

// What a controller may do on top of reading (ADR-034), named one route at a
// time for the same reason as above.
//
// The test for a route being here: it is something a person does to a session
// away from the desk — start one in a folder under home, carry one on,
// type into it, answer it, attach a photo to it, stop it — and it acts only on
// what Caprock itself started (rule 7 is enforced below this, in the agent
// manager, whoever asks).
//
// Deliberately absent although a controller is trusted to type:
//
//   - POST /v1/sessions/{id}/open-terminal — it opens a window on the Mac's
//     screen, which is not where the phone's owner is looking.
//   - GET /v1/editors, POST /v1/editors/open — the same, for an editor; the
//     handlers refuse anything not local as well (editor.go).
//   - GET /v1/browsers, POST /v1/browsers/open — the same, for a browser
//     (browser.go).
//   - /v1/settings, /v1/pair*, /v1/hive, POST /v1/tasks, /v1/orchestrator/*,
//     /v1/hooks/install, /v1/shutdown, /v1/update/check, /v1/report/test,
//     /v1/telegram*, /v1/gemini/ask — configuration of the machine, starting a fleet, or an
//     outbound call; none of them is "work on a session".
//   - POST /v1/tasks/{id}/verify — it runs the task's done-criteria commands.
var controllerRoutes = map[string]bool{
	// A link for this phone to another of the user's computers: only for a
	// phone the user ticked at this computer (phonecomputers.go).
	"POST /v1/computers/mine/{id}/phone": true,
	// Talks (ADR-110): start one with a person already linked, type into it,
	// and answer what it holds — Send, Edit, Drop, Continue, End — from the
	// phone, as the hold's notification asks (27-talks.md P1.3).
	"POST /v1/talks":                true,
	"POST /v1/talks/{id}/messages":  true,
	"POST /v1/talks/{id}/held/send": true,
	"POST /v1/talks/{id}/held/edit": true,
	"POST /v1/talks/{id}/held/drop": true,
	"POST /v1/talks/{id}/continue":  true,
	"POST /v1/talks/{id}/accept":    true,
	"POST /v1/talks/{id}/end":       true,
	// The outcome card (P2): propose or edit a version, accept the current
	// one, keep one in this machine's 2nd Brain.
	"POST /v1/talks/{id}/outcome":        true,
	"POST /v1/talks/{id}/outcome/accept": true,
	"POST /v1/talks/{id}/outcome/keep":   true,
	"POST /v1/agents":                    true, // start or continue a session; narrowed further in handleSpawn
	"GET /v1/agents/models":              true, // the start form's model list
	"GET /v1/agents/catalog":             true, // the start form's agents and their models
	"GET /v1/subscriptions":              true, // the start form's subscription picker (ADR-048)
	"GET /v1/recent-dirs":                true, // the start form's project list
	"GET /v1/browse":                     true, // the start form's folder picker, rooted inside home (handleBrowse)
	"GET /v1/browse/repos":               true, // the project search, same root (handleLocalRepos)
	"GET /v1/browse/stat":                true, // the start form's "exists / will be created", same root (handleBrowseStat)
	"GET /v1/sessions/{id}/relay":        true, // the brief a relay offers, to read before starting it
	"GET /v1/agents/{id}/term":           true, // the terminal: output, and typing
	"GET /v1/agents/{id}/exit":           true, // why its program ended at once, for the terminal's tab
	"POST /v1/agents/{id}/input":         true,
	"POST /v1/agents/{id}/signal":        true, // pause, resume, stop
	"POST /v1/paste":                     true, // a photo or file from the phone, typed in as its path
	// The Inbox: save a note, a link or a photo for later, and delete one
	// (03-contracts.md § Inbox). Nothing in it is typed anywhere until the
	// user starts a chat from it.
	"POST /v1/inbox":              true,
	"DELETE /v1/inbox/{id}":       true,
	"POST /v1/tasks/{id}/approve": true,
	"POST /v1/tasks/{id}/reject":  true,
	// Approve or decline a session's hand-over to another (ADR-127). The
	// approval is the phone's alone: signed with the key it enrolled, and
	// refused by the handler from anywhere but the phone (handoverPhone).
	"POST /v1/handovers/{id}/approve": true,
	"POST /v1/handovers/{id}/decline": true,

	// AI;DR on an answer the phone already shows (ADR-072): a call to the
	// user's own claude on the tap, kept in Caprock's own database; nothing
	// is typed into the session.
	"POST /v1/events/{id}/tldr": true,

	// Answer a permission prompt with a button (ADR-035).
	"POST /v1/agents/{id}/permission": true,
	// Answer a question dialog from its card in the chat (ADR-096,
	// 2026-12-07): the option pressed, or the Other row's text typed, in a
	// session Caprock started, as a button answers a permission prompt.
	"POST /v1/agents/{id}/answer": true,

	// Rename a session, as its tab and sidebar row do on the machine: a
	// label in Caprock's own database, which runs nothing.
	"PUT /v1/sessions/{id}/name": true,
	// Work / Personal on a folder under home, from New chat's Where step
	// (ADR-091): a label in Caprock's own database, which runs nothing.
	"PUT /v1/folder-labels": true,

	// "needs me?" / "not needed" on a guessed turn: a mark in the daemon's
	// memory, which runs nothing and types nothing.
	"PUT /v1/sessions/{id}/needs": true,

	// Archive a chat, and delete one (ADR-071, amending ADR-037 for chats
	// only): a chat is the user's own conversation, started from the phone
	// as often as not, and kept or thrown away there too. Its session is
	// removed with a tombstone as on the machine; a work session is not
	// removable from a phone.
	"PUT /v1/chats/{id}/archived": true,
	"DELETE /v1/chats/{id}":       true,

	// Change an owned session's permission mode (ADR-054): Shift+Tab typed
	// in, which a controller can already type, or the same conversation
	// resumed in a new process — as continuing one is. Bypass is allowed
	// as it is for a start (ADR-034); its one-time consent is the machine's.
	"POST /v1/agents/{id}/permission-mode": true,
	// ADR-135: the running session's model and effort, for this session only.
	"POST /v1/agents/{id}/model": true,

	// The chat field: send or queue a message, and change, drop or send now
	// one that waits (ADR-053). Typing, as /input is.
	"POST /v1/agents/{id}/queue":            true,
	"PATCH /v1/agents/{id}/queue/{qid}":     true,
	"DELETE /v1/agents/{id}/queue/{qid}":    true,
	"POST /v1/agents/{id}/queue/{qid}/send": true,
	// Send the messages an ended session never got to a new session of the
	// same agent in the same folder (ADR-053, 2026-10-27): a continue, as
	// POST /v1/agents with resume is, with the same checks.
	"POST /v1/agents/{id}/queue/resend": true,
	// Compact context (ADR-085): /compact through the same queue, typing
	// as the chat field does.
	"POST /v1/agents/{id}/compact": true,

	// Start work from the phone (21-app.md decision 8, ADR-034 amended):
	// add, create or clone a project under home, rename, pin or unlist one
	// (unlisting deletes nothing), and create or remove a worktree in one
	// under home. The folder checks are in the handlers. Shells are not
	// here: from the phone they are P1.
	"POST /v1/projects":                         true,
	"PATCH /v1/projects/{id}":                   true,
	"DELETE /v1/projects/{id}":                  true,
	"POST /v1/projects/{id}/worktrees":          true,
	"DELETE /v1/projects/{id}/worktrees/{name}": true,

	// Finish the work from the phone (ADR-034 amended 2026-10-06): stage,
	// unstage, discard (two-step), commit, push (never forced), pull
	// (fast-forward only) and fetch, in a worktree under home (changes.go).
	"POST /v1/projects/{id}/changes/stage":   true,
	"POST /v1/projects/{id}/changes/unstage": true,
	"POST /v1/projects/{id}/changes/discard": true,
	"POST /v1/projects/{id}/changes/commit":  true,
	"POST /v1/projects/{id}/changes/push":    true,
	"POST /v1/projects/{id}/changes/pull":    true,
	"POST /v1/projects/{id}/changes/fetch":   true,

	// Open a pull request from a worktree under home (pushing it first,
	// as the push above would), and read its state again now (WP-19).
	// Connecting GitHub and creating a repository stay on the machine.
	"POST /v1/projects/{id}/github/pr":      true,
	"POST /v1/projects/{id}/github/refresh": true,

	// A private module (ADR-076, amended 2026-10-21): whether the machine's
	// admin key is on and which installed modules it opens (never the key
	// itself), and each such module's own document store. The pages at
	// /x/<id>/ are a controller's too (deviceMay). Setting or clearing the
	// key and installing a module stay on the machine; the handlers check
	// the key and the role again (modules.go).
	"GET /v1/admin":                             true,
	"GET /v1/x/{id}/docs/{collection}":          true,
	"GET /v1/x/{id}/docs/{collection}/{doc}":    true,
	"PUT /v1/x/{id}/docs/{collection}/{doc}":    true,
	"PATCH /v1/x/{id}/docs/{collection}/{doc}":  true,
	"DELETE /v1/x/{id}/docs/{collection}/{doc}": true,
	// And what such a module says to the owner (amended 2026-10-22): a
	// message to the owner's own paired Telegram chat (and an edit of one
	// the module sent), and a desktop notification on the machine
	// (moduleout.go).
	"POST /v1/x/{id}/telegram":               true,
	"PATCH /v1/x/{id}/telegram/{message_id}": true,
	"POST /v1/x/{id}/notify":                 true,
	// And what waits on the owner in it, for its sidebar row
	// (moduleattention.go).
	"PUT /v1/x/{id}/attention": true,

	// Report a bug (ADR-073): the one outbound call a phone may make, because
	// the phone is where a bug is often met, and the report is typed or
	// dictated on its keyboard. It sends only what the user wrote and
	// attached, on their click, to caprock.dev support; it acts on no session
	// and changes nothing on the machine. A viewer cannot send one.
	"POST /v1/support": true,

	// Re-run a failing pull request's checks on GitHub, from the phone's
	// Fix CI row (owner, 2026-11-28): the failed jobs, else every finished
	// run — a write to the user's own repository with their own token, on
	// a confirmed tap, as on the machine. It runs nothing here. Update
	// branch stays a computer's.
	"POST /v1/sessions/{id}/prs/{number}/rerun": true,
}

// What a computer may do on top of a controller (ADR-067): the work surface
// of the machine itself, not a phone's limits. A computer is another Caprock
// daemon its owner paired with a code *for a computer* and then allowed by
// name on this machine; it reaches this API only through the relay channel,
// as a paired device. computerRoutes is a superset of controllerRoutes (the
// lookup reads both), still an allowlist: a route added later is closed to a
// computer until it is named here.
//
// On top of a controller's routes a computer may start a session with any
// folder, `command`, `args` or `chat` (handleSpawn skips
// controllerSpawnRefusal for it; the other "under home" narrowings are
// lifted too, phoneLimited), open shell tabs and their terminals, run the
// task board, the hive and the orchestrator, and read what the session deck
// reads (pull requests, CI, branches, a project's copies).
//
// What stays the machine's own, whatever the role — named here because the
// code decides, not taste (ADR-067):
//
//   - pairing, roles, codes, access from anywhere and the LAN switch
//     (/v1/pair/*, which the handlers also refuse off loopback): a computer
//     that could mint itself a second token would survive its own revocation;
//   - settings writes (PUT /v1/settings, Telegram, GitHub connect, custom
//     agents, subscriptions, Second Brain's settings): they hold the licence
//     key and the tokens of the integrations the owner turned on, and
//     repointing them would send this machine's data where its owner never
//     chose (rule 4, ADR-047);
//   - the doctor's stop (POST /v1/footprint/orphans/stop, ADR-059), the reap,
//     shutdown, the update check, hooks install, and the routes that open a
//     window on this machine's own screen (open-terminal, the editors);
//   - the machine's own controller routes (/v1/machines, /v1/m/…): access is
//     not transitive.
//
// Rule 7 holds below this, in the agent manager: a computer starts, types into
// or signals only what this daemon started.
var computerRoutes = map[string]bool{
	// Shell tabs and their terminals (handleStartShell; the agent routes a
	// controller has then reach a shell too, refuseShellToDevice).
	"POST /v1/shells": true,
	"GET /v1/shells":  true,
	// The task board, the hive and the orchestrator.
	"GET /v1/hive/starter":        true,
	"POST /v1/hive":               true,
	"POST /v1/tasks":              true,
	"POST /v1/tasks/{id}/verify":  true,
	"POST /v1/orchestrator/start": true,
	"POST /v1/orchestrator/stop":  true,
	"GET /v1/agents/custom":       true, // the start form lists them; setting them is the machine's
	"GET /v1/setup":               true, // the readiness a linked laptop shows (ADR-099); read only
	// Setting this computer up from the owner's other one (issue #1088): a
	// step of this computer's own checklist, run here on that click — the
	// command is the checklist's, never the caller's — and the runs' state.
	"POST /v1/setup/run":           true,
	"GET /v1/setup/runs":           true,
	"GET /v1/activity":             true,
	"GET /v1/overlap":              true,
	"GET /v1/update/busy":          true,
	"GET /v1/github/actions-usage": true,
	"GET /v1/github/statuspage":    true,
	// The session deck: a session's branches and Update branch on its pull
	// requests (its pull requests, CI, a job's log and Re-run are a phone's
	// too, above).
	"POST /v1/sessions/{id}/prs/{number}/update-branch": true,
	"GET /v1/sessions/{id}/branches":                    true,
	"GET /v1/sessions/{id}/ci/release":                  true,
	"GET /v1/sessions/{id}/ci/main":                     true,
	// The Release section's Re-run beside *master failed* (2026-11-30):
	// that commit's failed jobs on GitHub, as a pull request's Re-run.
	"POST /v1/sessions/{id}/ci/main/rerun": true,
	// …and beside a release build that stopped.
	"POST /v1/sessions/{id}/ci/release/rerun": true,
	"GET /v1/sessions/{id}/ci/stats":          true,
	"GET /v1/sessions/{id}/ci/costliest":      true,

	// Codex as Claude's helper in a session's project (#1351): `claude mcp
	// add|remove -s local codex` run here in that session's folder, on the
	// owner's click in the Inspector's Connectors section. A phone cannot.
	"PUT /v1/sessions/{id}/codex-helper": true,

	// A project's branches, copies and their clean-up, and its repositories.
	"GET /v1/projects/{id}/branches":         true,
	"GET /v1/projects/{id}/copies":           true,
	"POST /v1/projects/{id}/copies/remove":   true,
	"GET /v1/projects/{id}/cleanup":          true,
	"POST /v1/projects/{id}/cleanup":         true,
	"POST /v1/projects/{id}/cleanup/restore": true,
	"GET /v1/projects/scan":                  true,
	"POST /v1/projects/merge":                true,
	"POST /v1/projects/{id}/split":           true,

	// Claude Code's one-time bypass warning, accepted from New agent on the
	// owner's other computer (ADR-041, amended 2026-11-26): that sheet shows
	// the warning before a bypass start there, which this machine would
	// otherwise refuse (409 bypass_consent) or, if it could not tell, open on
	// Claude Code's own warning screen, whose default answer is No, exit. A
	// phone still cannot: the consent is a computer's, not a controller's.
	"POST /v1/claude/bypass-consent": true,

	// Credentials the owner sent from that computer on a click (ADR-107):
	// written into this one's secret store, never answered back.
	"POST /v1/secrets/receive": true,
	// A phone code for this computer, its phones and Cancel, asked from the
	// owner's other computer (OQ-33, pairphone.go): a phone code only, with
	// a phone's role, drawn as a QR there. A phone never reaches these.
	"GET /v1/pair/phones":         true,
	"POST /v1/pair/phones/code":   true,
	"DELETE /v1/pair/phones/code": true,
	// Git name and email and GitHub/GitLab sign-ins the owner's other
	// computer brought (ADR-113), set here through this one's own CLIs, and
	// signed out again on its Remove; an SSH key made here for git.
	"POST /v1/setup/carry":        true,
	"POST /v1/setup/carry/remove": true,
	// The owner's own computers, linked with each other from one of them
	// (ADR-067, amended 2026-12-29, mycomputers.go).
	"GET /v1/computers/links":      true,
	"POST /v1/computers/introduce": true,
	"POST /v1/computers/meet":      true,
	"POST /v1/computers/own":       true,
	"POST /v1/computers/part":      true,
	// A phone the user let into all of them, brought and taken back by the
	// computer they ticked it on (phonecomputers.go).
	"POST /v1/computers/phone":        true,
	"POST /v1/computers/phone/remove": true,
	// Sessions here from the user's other computers: who is live, a note,
	// and a task the user approved there (farsessions.go).
	"GET /v1/computers/sessions": true, "POST /v1/computers/tell": true, "POST /v1/computers/handovers": true, "GET /v1/computers/handovers/{id}": true,
	// This computer's own name, renamed from the owner's other computer
	// (2026-12-17): one name on both, and on the phones paired with this
	// one. A phone cannot.
	"PUT /v1/computer/name": true,
	// Files and folders the owner dropped on one of this computer's
	// sessions from their other one (issue #1346), written into that
	// session's folder in parts. A phone pastes through /v1/paste instead.
	"POST /v1/drop":            true,
	"POST /v1/drop/{id}/chunk": true,
	"POST /v1/drop/{id}/done":  true,
	"DELETE /v1/drop/{id}":     true,
	// A session the owner continues on another of their computers (ADR-137):
	// the end it leaves, read and packed, and the end it arrives at, started
	// here in a new worktree of a project this computer already has. The
	// owner's computers only: a phone cannot.
	"POST /v1/move/state":              true,
	"POST /v1/move/pack":               true,
	"POST /v1/move/pack/{id}/part":     true,
	"POST /v1/move/pack/{id}/finished": true,
	"DELETE /v1/move/pack/{id}":        true,
	"POST /v1/move/look":               true,
	"POST /v1/move/in":                 true,
	"POST /v1/move/in/{id}/part":       true,
	"POST /v1/move/in/{id}/start":      true,
	"GET /v1/move/in/{id}":             true,
	"DELETE /v1/move/in/{id}":          true,
	// How the setup a join key's plan runs here stands, from the computer
	// that made the key and drives it (ADR-108 amended 2026-12-10): kept for
	// `caprock join` here to print, nothing run.
	"POST /v1/setup/progress": true,
	// One 2nd Brain across the owner's computers (ADR-118): the home's
	// round, its memories in and this computer's back, through the link.
	"POST /v1/brain/sync": true,
	// One Telegram bot for all the owner's computers (ADR-047, amended
	// 2026-11-27): a computer with no bot of its own posts its messages
	// through this machine's, takes back the presses under them, and may
	// move the bot to itself. Not a settings write a computer may not make:
	// the bot keeps going to the chat the owner paired, and a move is said
	// in that chat. A phone never sends through: it has no alerts to send.
	"GET /v1/telegram/hub":           true,
	"POST /v1/telegram/hub/messages": true,
	"GET /v1/telegram/hub/presses":   true,
	"POST /v1/telegram/hub/results":  true,
	"POST /v1/telegram/hub/handover": true,
	// And a file for that chat, only from one of the user's own (My
	// computers): the handler checks it (2026-12-30).
	"POST /v1/telegram/hub/documents": true,
}

// What a person linked for Talks may do (ADR-110), and nothing else: not
// the reads a phone makes (pairedDeviceRoutes), not a controller's or a
// computer's routes, not the dashboard's live stream, not a private
// module's pages. Another person's Caprock delivers envelopes into a Talk
// the two share and reads what this side holds of one, asks where its link
// stands and withdraws it (its owner's Remove). An allowlist like the
// others, read on its own: a route added later is closed to a person until
// it is named here.
var personRoutes = map[string]bool{
	"POST /v1/talks/inbox":       true,
	"GET /v1/talks/inbox/{talk}": true,
	"GET /v1/pair/me":            true,
	"DELETE /v1/pair/me":         true,
}

// personMay decides one request from a person linked for Talks.
func (s *Server) personMay(r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/v1/") {
		return false
	}
	_, pattern := s.mux.Handler(r)
	return personRoutes[pattern] && controllerMethod(r.Method, pattern)
}

// deviceVerdict is what a role may do with one request.
type deviceVerdict int

const (
	mayNot          deviceVerdict = iota // no device may
	mayIfController                      // a controller may, a viewer may not
	mayServe                             // this device may
)

// deviceMay decides one request from a paired device, by its role and kind.
func (s *Server) deviceMay(r *http.Request, dev *pairing.Device) deviceVerdict {
	role := dev.Role
	if strings.HasPrefix(r.URL.Path, "/x/") {
		// A private module's pages (ADR-076, amended 2026-10-21): read, and
		// only by a controller; the handler checks the key and the role again.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return mayNot
		}
		if role == pairing.RoleController {
			return mayServe
		}
		return mayIfController
	}
	if !strings.HasPrefix(r.URL.Path, "/v1/") {
		// The dashboard's own files and /healthz, open even before pairing.
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			return mayServe
		}
		return mayNot
	}
	_, pattern := s.mux.Handler(r)
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && pairedDeviceRoutes[pattern] {
		return mayServe
	}
	// Any paired device may withdraw itself (ADR-067): what a computer's
	// Forget asks, and nothing a device could widen.
	if r.Method == http.MethodDelete && pattern == "DELETE /v1/pair/me" {
		return mayServe
	}
	if dev.Kind == pairing.KindMachine && computerRoutes[pattern] && controllerMethod(r.Method, pattern) {
		if role == pairing.RoleController {
			return mayServe
		}
		return mayIfController
	}
	if !controllerRoutes[pattern] || !controllerMethod(r.Method, pattern) {
		return mayNot
	}
	if role == pairing.RoleController {
		return mayServe
	}
	return mayIfController
}

// controllerMethod reports whether method is the one pattern names. The
// router already dispatches by method, so a POST to a GET-only route matches
// no pattern of ours; this keeps a HEAD on a GET route behaving as the router
// would and rules out anything else reaching a controller route by accident.
func controllerMethod(method, pattern string) bool {
	m, _, _ := strings.Cut(pattern, " ")
	if m == http.MethodGet {
		return method == http.MethodGet || method == http.MethodHead
	}
	return method == m
}

// fromPairedDevice reports whether r came over the network from a paired
// device rather than from this machine. Meaningful only for a request the gate
// has already let through.
func (s *Server) fromPairedDevice(r *http.Request) bool {
	if isLocal(r) {
		return false
	}
	ps, _ := s.lanState()
	return ps != nil
}

// pairingGate refuses a networked request that has not proved itself, and a
// paired device asking for more than reading.
//
// It returns the request to carry on with: the same one for loopback, and one
// whose context names the device for a request from the network, so handlers
// can audit and narrow what a controller does (deviceFrom).
func (s *Server) pairingGate(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	status, reason, dev := s.gateDevice(r)
	if status == 0 {
		if dev != nil {
			r = r.WithContext(context.WithValue(r.Context(), deviceKey{}, dev))
		}
		return r, true
	}
	detail := "Open the Caprock app on your computer: Settings \u2192 Use on your phone \u2192 Connect a phone, and scan it with this device."
	if status == http.StatusForbidden {
		switch reason {
		case pendingRefusal:
			detail = "On the machine Caprock runs on, press Allow beside this computer's name, or run `caprock machines allow <name>` there."
		case personRefusal:
			detail = "A person linked for Talks reaches that Talk's inbox and nothing else on this machine."
		case viewerRefusal:
			detail = "To start, type into or stop sessions from here, open the Caprock app on your computer: Settings \u2192 Use on your phone, then press \u201cAllow control\u201d next to this device."
		default:
			detail = "Settings, pairing, the task runner and opening a terminal window happen on the machine Caprock runs on."
		}
	}
	writeJSON(w, status, map[string]string{"error": reason, "detail": detail})
	return r, false
}

// phoneLimited reports whether r came from a paired device held to a phone's
// limits (ADR-034): folders under home, no command or shell of its own. A
// computer the owner allowed (ADR-067) is not — it has the machine's work
// surface — and neither is the machine itself.
func phoneLimited(r *http.Request) bool {
	d := deviceFrom(r)
	return d != nil && d.Kind != pairing.KindMachine
}

// deviceKey carries the paired device that made a request, in its context.
type deviceKey struct{}

// deviceFrom is the paired device that made r, or nil for a request from this
// machine (or from anywhere while network access is off).
func deviceFrom(r *http.Request) *pairing.Device {
	d, _ := r.Context().Value(deviceKey{}).(*pairing.Device)
	return d
}

// deviceTokenOf reads the device token from wherever this request could carry
// one.
//
// A normal fetch() sends a header. A WebSocket cannot: the browser's
// constructor takes a URL and a list of subprotocols and nothing else, so the
// token rides in as `caprock.device.<token>` and the server echoes it back to
// complete the handshake. Not a query parameter, which would be written into
// every access log and every browser history entry on the device.
func deviceTokenOf(r *http.Request) string {
	if t := r.Header.Get(deviceTokenHeader); t != "" {
		return t
	}
	for _, p := range strings.Split(r.Header.Get("Sec-WebSocket-Protocol"), ",") {
		p = strings.TrimSpace(p)
		if after, ok := strings.CutPrefix(p, "caprock.device."); ok {
			return after
		}
	}
	return ""
}
