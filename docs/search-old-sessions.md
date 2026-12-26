# How do I search old Claude Code and Codex sessions?

Claude Code and Codex each list their own past sessions when you resume: `claude --resume` and `codex resume --all`.
To search what the agents wrote, across every project and both agents at once, use Caprock: in a terminal,

```bash
caprock search "rate limit"
```

prints each matching reply with its date, agent and project, and the command that resumes the session. The app has the
same search on its **Memory** screen.

## With Claude Code alone

```bash
claude --resume
```

The list starts with the sessions of the folder you are in. Press **Ctrl+A** for every project on the computer,
and type to narrow the list. Enter continues the session.

Claude Code deletes transcripts after 30 days by default. To keep them longer, set `cleanupPeriodDays` in
`~/.claude/settings.json` ([Claude Code's docs](https://code.claude.com/docs/en/claude-directory#cleaned-up-automatically)).

## With Codex alone

```bash
codex resume --all
```

Without `--all` the list holds only the sessions of the folder you are in.

## With Caprock

Caprock is a free, open-source desktop app for macOS, Windows and Linux. It reads the sessions already on your computer
the first time it runs, and new ones as they happen. [Install it](install.md)

1. **You remember what was said.** Press ⌘K (Ctrl+Shift+K on Windows and Linux), type *Memory* and open it. Search for a name, an error or a decision.
   Each answer opens the moment in the session where it was written.
2. **You remember what you asked.** Press the same keys and type a word from your prompt, or from the session's title,
   project or branch. Past sessions are listed under *History*.
3. **You are in a terminal.** `caprock search "words"`, narrowed with `--agent`, `--project` and `--since`.
   [The command, and where to find it when only the app is installed](command-line.md#which-session-was-it)
4. **You want an agent to look.** Connect Caprock to your agents and ask in plain words. They search with the
   `search_prose` tool. [Connect your agents](mcp.md)

Caprock keeps what it has read in its own database on your computer, so a session stays searchable after Claude Code
deletes its transcript.

## Limits

- Caprock cannot bring back a transcript that was deleted before it was installed.
- The Memory screen and `caprock search` show what the agent wrote, found by its own words or by those of the question
  it answers. Gemini CLI's replies are not read: find its sessions by your question, under *History* in the app.
- Once its transcript is deleted, a session can be read and searched, but Claude Code cannot continue it.
- The search matches words, not meaning.
- The database can contain secrets that were in your sessions. Do not share it.

Which agents are read, and how: [the agents Caprock reads and starts](agents.md).
