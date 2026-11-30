package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Print mode (`-p`): what Second Brain's extraction calls (internal/brain).
// It checks the flags the daemon must pass — a run that would load the
// user's hooks, write a transcript or give the model tools exits 2 — reads
// the prompt from stdin, and answers in the shape of `claude -p
// --output-format json`: one memory per agent passage, at most three, kinds
// and topics guessed from the words, with a usage block and a cost. No model,
// no network. A re-tag prompt (internal/brain, retag.go) is answered with
// keywords per note instead (retagAnswer). FAKECLAUDE_PRINT_FAIL=1 makes it
// fail as a refused login does; FAKECLAUDE_PRINT_DELAY_MS makes each answer
// take that long.
func printMode(args []string) {
	need := map[string]bool{"--no-session-persistence": false, "--output-format=json": false, "--tools=": false, "--setting-sources=local": false, "--settings": false}
	for i, a := range args {
		next := ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		switch a {
		case "--no-session-persistence":
			need[a] = true
		case "--output-format":
			need["--output-format="+next] = true
		case "--tools":
			need["--tools="+next] = true
		case "--setting-sources":
			need["--setting-sources="+next] = true
		case "--settings":
			b, err := os.ReadFile(next)
			need[a] = err == nil && strings.Contains(string(b), `"disableAllHooks": true`)
		}
	}
	for k, ok := range need {
		if !ok {
			fmt.Fprintf(os.Stderr, "fake-claude: print mode without %s\n", k)
			os.Exit(2)
		}
	}
	if os.Getenv("FAKECLAUDE_PRINT_FAIL") == "1" {
		fmt.Fprintln(os.Stderr, "Invalid API key · Please run /login")
		os.Exit(1)
	}
	in, _ := io.ReadAll(os.Stdin)
	// FAKECLAUDE_PRINT_DELAY_MS makes a read take that long, so a preview
	// shows the Second Brain screen reading a session, as a real model does.
	if ms, err := strconv.Atoi(os.Getenv("FAKECLAUDE_PRINT_DELAY_MS")); err == nil && ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
	if strings.Contains(string(in), "The notes, one per line") {
		retagAnswer(string(in))
	}
	if strings.Contains(string(in), "CAPROCK-TALK-TURN v1") {
		talkAnswer(string(in))
	}
	type mem struct {
		Kind    string   `json:"kind"`
		Title   string   `json:"title"`
		Summary string   `json:"summary"`
		Topics  []string `json:"topics"`
		Passage int      `json:"passage"`
		Related []int    `json:"related,omitempty"`
	}
	mems := []mem{}
	re := regexp.MustCompile(`(?m)^\[(\d+)\] Agent: (.+)$`)
	for _, m := range re.FindAllStringSubmatch(string(in), -1) {
		if len(mems) == 3 {
			break
		}
		text := m[2]
		var n int
		fmt.Sscan(m[1], &n)
		title := text
		if i := strings.Index(title, ". "); i > 0 {
			title = title[:i]
		}
		if r := []rune(title); len(r) > 80 {
			title = string(r[:79]) + "…"
		}
		low := strings.ToLower(text)
		kind := "idea"
		switch {
		case strings.Contains(low, "decid") || strings.Contains(low, "decision"):
			kind = "decision"
		case strings.Contains(low, "finding") || strings.Contains(low, "turned out") || strings.Contains(low, "because"):
			kind = "finding"
		case strings.Contains(low, "?"):
			kind = "question"
		}
		topics := []string{}
		for _, w := range []string{"sqlite", "cache", "webhooks", "pagination", "react", "billing", "tests"} {
			if strings.Contains(low, strings.TrimSuffix(w, "s")) && len(topics) < 2 {
				topics = append(topics, w)
			}
		}
		if len(topics) == 0 {
			topics = append(topics, "notes")
		}
		r := []rune(text)
		if len(r) > 400 {
			text = string(r[:399]) + "…"
		}
		mm := mem{Kind: kind, Title: title, Summary: text, Topics: topics, Passage: n}
		if len(mems) > 0 {
			mm.Related = []int{len(mems) - 1}
		}
		mems = append(mems, mm)
	}
	out := map[string]any{
		"type": "result", "subtype": "success", "is_error": false,
		"result":            "",
		"structured_output": map[string]any{"memories": mems},
		"total_cost_usd":    0,
		"usage":             map[string]int{"input_tokens": len(in) / 4, "output_tokens": 50 * len(mems), "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0},
		"modelUsage":        map[string]any{"fake-claude": map[string]int{}},
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
	os.Exit(0)
}

// retagAnswer answers a re-tag: for every `#id kind: title` line, the
// title's ASCII words, lowercased, as its keywords (at most eight), or
// "note" when it has none.
func retagAnswer(in string) {
	type tag struct {
		ID       int64    `json:"id"`
		Keywords []string `json:"keywords"`
	}
	tags := []tag{}
	re := regexp.MustCompile(`(?m)^#(\d+) [a-z]+: (.*)$`)
	word := regexp.MustCompile(`[A-Za-z]{3,}`)
	for _, m := range re.FindAllStringSubmatch(in, -1) {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		title := m[2]
		if i := strings.Index(title, " — "); i >= 0 {
			title = title[:i]
		}
		kw := []string{}
		for _, w := range word.FindAllString(title, 8) {
			kw = append(kw, strings.ToLower(w))
		}
		if len(kw) == 0 {
			kw = append(kw, "note")
		}
		tags = append(tags, tag{ID: id, Keywords: kw})
	}
	out := map[string]any{
		"type": "result", "subtype": "success", "is_error": false,
		"result":            "",
		"structured_output": map[string]any{"tags": tags},
		"total_cost_usd":    0,
		"usage":             map[string]int{"input_tokens": len(in) / 4, "output_tokens": 20 * len(tags), "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0},
		"modelUsage":        map[string]any{"fake-claude": map[string]int{}},
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
	os.Exit(0)
}

// talkAnswer answers a Talk turn (internal/talks): an opening that repeats
// the goal when the transcript is empty, else a reply that repeats the
// last line's first 80 characters — so a term in one side's message comes
// back in the other's, which is how the smoke test meets the guard. The
// prompt holding FAKETALK_DONE sets done, FAKETALK_OWNER needs_owner, and
// FAKETALK_OUTCOME an outcome card with each side's first message. Each
// turn reports $0.01.
func talkAnswer(in string) {
	goal := ""
	if m := regexp.MustCompile(`(?m)^Goal: (.*)$`).FindStringSubmatch(in); m != nil {
		_ = json.Unmarshal([]byte(m[1]), &goal)
	}
	type line struct {
		From string `json:"from"`
		Text string `json:"text"`
	}
	var lines []line
	for _, l := range strings.Split(in, "\n") {
		var ln line
		if strings.HasPrefix(l, `{"from":`) && json.Unmarshal([]byte(l), &ln) == nil {
			lines = append(lines, ln)
		}
	}
	msg := "Opening: " + goal
	mine := 0
	if len(lines) > 0 {
		last := []rune(lines[len(lines)-1].Text)
		if len(last) > 80 {
			last = last[:80]
		}
		for _, l := range lines {
			if l.From == "you" {
				mine++
			}
		}
		msg = fmt.Sprintf("Reply %d to: %s", mine+1, string(last))
	}
	answer := map[string]any{
		"message": msg, "note": "fake note, never sent", "sources": []string{},
		"done": strings.Contains(in, "FAKETALK_DONE"), "needs_owner": strings.Contains(in, "FAKETALK_OWNER"),
	}
	if strings.Contains(in, "FAKETALK_OUTCOME") && mine == 0 {
		// An outcome card with this side's first message, its decision the
		// message itself, so a term in it meets the guard as the message does.
		answer["outcome"] = map[string]any{
			"decision": "Card: " + msg, "open": []string{"the date"},
			"actions": []map[string]string{{"who": "both", "what": "confirm", "by": "Friday"}}, "sources": []string{},
		}
	}
	out := map[string]any{
		"type": "result", "subtype": "success", "is_error": false,
		"result":            "",
		"structured_output": answer,
		"total_cost_usd":    0.01,
		"usage":             map[string]int{"input_tokens": len(in) / 4, "output_tokens": 30, "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0},
		"modelUsage":        map[string]any{"fake-claude": map[string]int{}},
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
	os.Exit(0)
}
