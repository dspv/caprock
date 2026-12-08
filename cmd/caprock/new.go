package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/remote"
)

// Exit codes of `caprock new`, for the program that runs it.
const (
	newExitFailed   = 1 // the daemon refused or failed the start
	newExitUsage    = 2 // the command line or the folder is wrong
	newExitNoDaemon = 3 // Caprock is not running
	newExitBypass   = 4 // bypass needs its one-time consent in Caprock first
)

// codedError is an error with the exit code the process ends with; main
// prints it and exits with that code.
type codedError struct {
	code int
	msg  string
}

func (e codedError) Error() string { return e.msg }

func usageErr(format string, a ...any) error {
	return codedError{code: newExitUsage, msg: fmt.Sprintf(format, a...)}
}

// newOptions is `caprock new`'s command line, resolved.
type newOptions struct {
	Cwd          string
	Name         string
	Prompt       string
	Agent        string
	Mode         string
	Subscription string
	Open         bool
	JSON         bool
}

// newResult is what `caprock new --json` prints.
type newResult struct {
	SessionID string `json:"session_id"`
	Name      string `json:"name"`
	Cwd       string `json:"cwd"`
	// Link opens the session on a paired phone; "" when there is none, and
	// LinkNote says why.
	Link      string `json:"link"`
	LocalLink string `json:"local_link"`
	LinkNote  string `json:"link_note,omitempty"`
	// OpenTab is true when --open was asked for and Caprock will open the
	// session as a tab in the computer's app; absent otherwise.
	OpenTab bool `json:"open_tab,omitempty"`
}

func newCmd() *cobra.Command {
	var (
		o          newOptions
		promptFile string
	)
	c := &cobra.Command{
		Use:   "new",
		Short: "Start a session in a folder, with a name and a first prompt, and print a link that opens it on your phone",
		Long: "Starts a session through the running Caprock, the way New agent does, and prints its id, a link that\n" +
			"opens it in Caprock on a paired phone, and its address on this computer's dashboard.\n\n" +
			"The phone link is the phone's page (m.caprock.dev) while access from anywhere is on (`caprock remote on`);\n" +
			"with only phone access on the Wi-Fi or Tailscale it is that address, which works on that network; with\n" +
			"neither there is no phone link and the output says so.\n\n" +
			"The prompt is --prompt, or a file with --prompt-file, or standard input with --prompt-file -.\n\n" +
			"With --open the session also becomes an open tab in the Caprock app on this computer, in the background\n" +
			"(the tab in front stays in front), and so shows under Continue on a paired phone. With no Caprock window\n" +
			"open, the tab opens the next time one opens, within 24 hours, unless the session has ended by then.\n\n" +
			"Exit codes: 0 started; 1 Caprock refused or failed the start; 2 a wrong flag or folder;\n" +
			"3 Caprock is not running; 4 bypass needs its one-time consent in Caprock on this computer first.",
		Example: "  caprock new --cwd ~/code/shop --name \"Fix checkout\" --prompt \"The checkout test fails; fix it\"\n" +
			"  git diff | caprock new --cwd . --name Review --prompt-file -\n" +
			"  caprock new --cwd . --name Nightly --prompt-file task.md --mode acceptEdits --subscription Work --json\n" +
			"  caprock new --cwd . --name Docs --prompt \"Update the README\" --open",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := o.resolve(promptFile, cmd.InOrStdin(), cmd.Flags().Changed("prompt")); err != nil {
				return err
			}
			rt, err := runningDaemon()
			if err != nil {
				return codedError{code: newExitNoDaemon, msg: "caprock is not running: start it with `caprock up`, or open the Caprock app"}
			}
			return runNew(fmt.Sprintf("http://127.0.0.1:%d", rt.Port), o, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	c.Flags().StringVar(&o.Cwd, "cwd", "", "the folder the session works in (required)")
	c.Flags().StringVar(&o.Name, "name", "", "the session's name, as Rename sets it")
	c.Flags().StringVar(&o.Prompt, "prompt", "", "the first message, sent as the session starts")
	c.Flags().StringVar(&promptFile, "prompt-file", "", "read the first message from this file; - reads standard input")
	c.Flags().StringVar(&o.Agent, "agent", "claude", "the agent to start: claude, codex, opencode, gemini, …")
	c.Flags().StringVar(&o.Mode, "mode", "", "the permission mode: "+strings.Join(agents.PermissionModes, ", ")+" (default: Caprock's setting)")
	c.Flags().StringVar(&o.Subscription, "subscription", "", "the subscription to run on, by its id or its label in Settings → Subscriptions")
	c.Flags().BoolVar(&o.Open, "open", false, "also open the session as a tab in the Caprock app, in the background")
	c.Flags().BoolVar(&o.JSON, "json", false, "print {session_id, name, cwd, link, local_link, open_tab?} as JSON")
	return c
}

// resolve checks the command line before anything is asked of the daemon:
// the folder exists, one prompt source, a mode Claude Code knows.
func (o *newOptions) resolve(promptFile string, stdin io.Reader, promptSet bool) error {
	if strings.TrimSpace(o.Cwd) == "" {
		return usageErr("--cwd is required: the folder the session works in")
	}
	cwd := o.Cwd
	if rest, ok := strings.CutPrefix(cwd, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		if home, err := os.UserHomeDir(); err == nil {
			cwd = home + rest
		}
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return usageErr("--cwd %s: %v", o.Cwd, err)
	}
	fi, err := os.Stat(abs)
	switch {
	case err != nil:
		return usageErr("--cwd %s: no such folder", abs)
	case !fi.IsDir():
		return usageErr("--cwd %s: not a folder", abs)
	}
	o.Cwd = abs
	if promptFile != "" {
		if promptSet {
			return usageErr("pass --prompt or --prompt-file, not both")
		}
		var b []byte
		if promptFile == "-" {
			b, err = io.ReadAll(io.LimitReader(stdin, 512<<10))
		} else {
			b, err = os.ReadFile(promptFile)
		}
		if err != nil {
			return usageErr("--prompt-file %s: %v", promptFile, err)
		}
		o.Prompt = string(b)
	}
	o.Prompt = strings.TrimSpace(o.Prompt)
	if o.Agent == "" {
		o.Agent = agents.AgentClaude
	}
	if o.Mode != "" && o.Agent == agents.AgentClaude && !agents.IsPermissionMode(o.Mode) {
		return usageErr("--mode %q: one of %s", o.Mode, strings.Join(agents.PermissionModes, ", "))
	}
	return nil
}

// runNew starts the session through the daemon at base and prints the result.
func runNew(base string, o newOptions, out, errOut io.Writer) error {
	hc := &http.Client{Timeout: 2 * time.Minute}
	sub, err := resolveSubscription(hc, base, o.Agent, o.Subscription)
	if err != nil {
		return err
	}
	body := map[string]any{"cwd": o.Cwd, "agent": o.Agent}
	if o.Prompt != "" {
		body["prompt"] = o.Prompt
	}
	if o.Mode != "" {
		body["permission_mode"] = o.Mode
	}
	if sub != "" {
		body["subscription"] = sub
	}
	if o.Name != "" {
		body["name"] = o.Name
	}
	if o.Open {
		body["open_tab"] = true
	}
	var started struct {
		SessionID string `json:"session_id"`
		Cwd       string `json:"cwd"`
		Name      string `json:"name"`
		OpenTab   bool   `json:"open_tab"`
		Error     string `json:"error"`
		Code      string `json:"code"`
	}
	status, plain, err := callJSON(hc, http.MethodPost, base+"/v1/agents", body, &started)
	if err != nil {
		return codedError{code: newExitFailed, msg: "could not reach Caprock: " + err.Error()}
	}
	switch {
	case status == http.StatusConflict && started.Code == "bypass_consent":
		return codedError{code: newExitBypass, msg: started.Error}
	case status != http.StatusOK || started.SessionID == "":
		msg := started.Error
		if msg == "" {
			msg = plain
		}
		if msg == "" {
			msg = fmt.Sprintf("the start was refused (%d %s)", status, http.StatusText(status))
		}
		return codedError{code: newExitFailed, msg: msg}
	}
	res := newResult{SessionID: started.SessionID, Cwd: started.Cwd, Name: started.Name, OpenTab: o.Open && started.OpenTab}
	if res.Cwd == "" {
		res.Cwd = o.Cwd
	}
	if o.Open && !started.OpenTab {
		// A daemon from before open_tab ignores it, and says nothing back.
		fmt.Fprintln(errOut, "note: the session started, but this Caprock cannot open it as a tab; open it from the sidebar or update Caprock")
	}
	if o.Name != "" && started.Name == "" {
		// A daemon from before POST /v1/agents took a name ignores it: name
		// the session the way Rename does.
		var renamed struct {
			Name string `json:"name"`
		}
		if st, _, err := callJSON(hc, http.MethodPut, base+"/v1/sessions/"+url.PathEscape(res.SessionID)+"/name", map[string]string{"name": o.Name}, &renamed); err == nil && st == http.StatusOK {
			res.Name = renamed.Name
		} else {
			fmt.Fprintln(errOut, "note: the session started, but could not be named")
		}
	}
	res.LocalLink = base + "/#/session/" + url.PathEscape(res.SessionID)
	res.Link, res.LinkNote = phoneLink(hc, base, res.SessionID)
	if o.JSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false) // the link's & as it is
		return enc.Encode(res)
	}
	fmt.Fprintf(out, "started  %s\n", res.SessionID)
	if res.Name != "" {
		fmt.Fprintf(out, "name     %s\n", res.Name)
	}
	fmt.Fprintf(out, "folder   %s\n", res.Cwd)
	if res.OpenTab {
		fmt.Fprintln(out, "tab      opens in the Caprock app")
	}
	if res.Link != "" {
		fmt.Fprintf(out, "phone    %s\n", res.Link)
	} else {
		fmt.Fprintln(out, "phone    no link")
	}
	if res.LinkNote != "" {
		fmt.Fprintf(out, "         %s\n", res.LinkNote)
	}
	fmt.Fprintf(out, "local    %s\n", res.LocalLink)
	return nil
}

// phoneLink is the address that opens the session on a paired phone, and a
// note when it is limited or missing. Access from anywhere gives the phone's
// page with this machine's relay id (remote.SessionLink); phone access on the
// Wi-Fi or Tailscale gives the dashboard there, which a phone reaches only on
// that network; with neither there is none.
func phoneLink(hc *http.Client, base, id string) (link, note string) {
	const turnOn = "turn on access from anywhere: `caprock remote on`, or Caprock → Settings → Use on your phone"
	var st struct {
		Enabled bool   `json:"enabled"`
		URL     string `json:"url"`
		Remote  *struct {
			Enabled bool   `json:"enabled"`
			App     string `json:"app"`
			HostID  string `json:"host_id"`
			Name    string `json:"name"`
		} `json:"remote"`
	}
	if code, _, err := callJSON(hc, http.MethodGet, base+"/v1/pair/state", nil, &st); err != nil || code != http.StatusOK {
		return "", "could not read whether phone access is on; for a phone link, " + turnOn
	}
	if r := st.Remote; r != nil && r.Enabled && r.App != "" && r.HostID != "" {
		return remote.SessionLink(r.App, r.HostID, r.Name, id), ""
	}
	if st.Enabled && st.URL != "" {
		return strings.TrimRight(st.URL, "/") + "/#/session/" + url.PathEscape(id),
			"opens only on this computer's network (Wi-Fi or Tailscale); for a link that works anywhere, " + turnOn
	}
	return "", "access from anywhere is off; for a phone link, " + turnOn
}

// resolveSubscription turns --subscription into the id the daemon takes: an
// id as it is, or the label of one of the agent's subscriptions.
func resolveSubscription(hc *http.Client, base, agent, want string) (string, error) {
	want = strings.TrimSpace(want)
	if want == "" || want == "default" {
		return want, nil
	}
	var list struct {
		Agents []struct {
			Agent         string `json:"agent"`
			Subscriptions []struct {
				ID    string `json:"id"`
				Label string `json:"label"`
			} `json:"subscriptions"`
		} `json:"agents"`
	}
	// A daemon that cannot list them judges the id itself.
	if code, _, err := callJSON(hc, http.MethodGet, base+"/v1/subscriptions", nil, &list); err != nil || code != http.StatusOK {
		return want, nil //nolint:nilerr // not listed is not a refusal
	}
	var labels, byLabel []string
	for _, a := range list.Agents {
		for _, s := range a.Subscriptions {
			if s.ID == want {
				return want, nil
			}
			if a.Agent != agent {
				continue
			}
			labels = append(labels, s.Label)
			if strings.EqualFold(strings.TrimSpace(s.Label), want) {
				byLabel = append(byLabel, s.ID)
			}
		}
	}
	switch len(byLabel) {
	case 1:
		return byLabel[0], nil
	case 0:
		if len(labels) == 0 {
			return "", usageErr("--subscription %q: %s has no subscriptions in Caprock", want, agent)
		}
		return "", usageErr("--subscription %q: no %s subscription has that id or label (labels: %s)", want, agent, strings.Join(labels, ", "))
	default:
		return "", usageErr("--subscription %q: %d %s subscriptions have that label; pass its id", want, len(byLabel), agent)
	}
}

// callJSON sends body (when not nil) as JSON and decodes the answer into out,
// whatever its status, which it returns — with the answer's text when it was
// a plain-text error rather than JSON.
func callJSON(hc *http.Client, method, u string, body, out any) (status int, plain string, err error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, "", err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, u, rd)
	if err != nil {
		return 0, "", err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if len(bytes.TrimSpace(raw)) == 0 || out == nil {
		return resp.StatusCode, "", nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		if resp.StatusCode == http.StatusOK {
			return resp.StatusCode, "", err
		}
		// A plain-text error (http.Error): its text is the message.
		return resp.StatusCode, strings.TrimSpace(string(raw)), nil
	}
	return resp.StatusCode, "", nil
}
