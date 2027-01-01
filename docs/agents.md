# The agents Caprock reads and starts

Claude Code, Codex, OpenCode, Gemini CLI, Cursor, Hermes Agent, DeepSeek Harness and Antigravity: how each one is read, what its cost figures mean, and what is not covered.

## Which agents

Run [OpenCode](https://github.com/anomalyco/opencode),
[Codex](https://developers.openai.com/codex),
[DeepSeek Harness](https://github.com/deepseek-ai/DeepSeek-Harness),
[Hermes Agent](https://github.com/NousResearch/hermes-agent),
[Cursor](https://cursor.com),
[Antigravity](https://antigravity.google) or
[Gemini CLI](https://github.com/google-gemini/gemini-cli) too? All are shown on
the same screens — OpenCode, Hermes Agent and Cursor from their own databases, Codex,
DeepSeek Harness and Antigravity from the transcripts they write, Gemini through the
telemetry it writes when Caprock starts it. See
[OpenCode, Codex and DeepSeek Harness](#opencode-codex-and-deepseek-harness) and
[Hermes Agent](#hermes-agent), [Cursor](#cursor) and [Antigravity](#antigravity) for what that covers and what it does not.

Caprock starts Codex, OpenCode (1 or 2, whichever `opencode --version`
says is installed), Gemini CLI, Hermes Agent and Cursor's `cursor-agent` sessions too: whichever of them
is installed appears next to Claude Code in the New Session dialog — same
terminal, same directory picker, its own filter chip — and the dialog remembers
the one you picked last. A Codex or OpenCode session started here shows its
cost and answers on the same page as its terminal, and one that has ended can
be continued with "continue here". "Continue in…" on any session starts a new
one in the agent of your choice with a summary you read first — what the agent
last said, what changed in the folder, the PRs it opened. For Gemini, install
the CLI
(`npm install -g @google/gemini-cli`).
With a Gemini key set (see [Spend controls, Gemini and the weekly report](costs.md#spend-controls-gemini-and-the-weekly-report) for where), Caprock passes it to
the child process. Gemini has no hooks, and the session history it keeps
for itself is not something Caprock reads; it does write OpenTelemetry, and
Caprock asks it to write that to a file it then reads
(`GEMINI_TELEMETRY_OUTFILE`);
what you ask it is kept there too, so the Memory screen can find a Gemini
session by your question. Starting and watching Gemini sessions is free, like
every other agent.

## Antigravity

Caprock reads Google Antigravity's sessions — the `agy` CLI's, the IDE's and
app's, and the ones Orca runs — from the transcripts they keep under
`~/.gemini` and, for Orca's, in Orca's own folder. There is nothing to
configure: prompts, replies and tool calls appear beside your other agents',
in search and in 2nd Brain.

- **Tokens and cost** show only when Antigravity wrote them into the
  transcript. Where it did not, the session says so instead of showing a guess.
- **Read only.** Caprock does not start or continue Antigravity sessions, and
  installs nothing into it.
- **Not tried on a live Antigravity yet.** The format comes from the source of
  Orca, which reads the same files. If your sessions do not show,
  tell us in *Report a bug*.

## OpenCode, Codex and DeepSeek Harness

Caprock also reads [OpenCode](https://github.com/anomalyco/opencode),
[Codex](https://developers.openai.com/codex) and
[DeepSeek Harness](https://github.com/deepseek-ai/DeepSeek-Harness) sessions, on
the same screens as Claude Code. A machine that runs more than one has its spend
split across tools that each see part of it; here the projects list, the history
and the cost add up over all of them, and the rows carry each agent's own mark
so you can still tell them apart.

**Or see one at a time.** The Home screen carries
`all / claude / opencode / gemini / codex / deepseek / antigravity / hermes / cursor` in the middle of its
header, and it applies to the whole screen — today's totals, the live pulse, the
activity feed, the projects list and the session cards all answer the same
question. It appears only on a machine that runs more than one.

Nothing to configure for any of them. OpenCode is found through its own
database, opened read-only — OpenCode 1 and OpenCode 2 alike, including a
database OpenCode 2 migrated from 1, where each session is counted once; Codex through the transcript it writes per session,
under `$CODEX_HOME` (or `~/.codex`), archived sessions included; DeepSeek
Harness through the transcript it writes per session. No shim, no
settings file to edit, and sessions from before you installed Caprock are
included, because each tool keeps its own history. What OpenCode, Codex and
DeepSeek Harness wrote back is searchable on the Memory screen beside Claude's.

**The cost works differently for each, and it matters.** OpenCode computes its
own figures and Caprock passes them through, so they match what OpenCode
reports. Codex reports how many tokens a turn used but never what it cost, so
those are priced from Caprock's own table of OpenAI list prices. Like every
number here, both are modelled from list prices, not a bill.

Three things about Codex figures worth knowing:

- A turn whose transcript does not name the model it ran on keeps its tokens and
  shows **no cost**, rather than a guessed one. `caprock status` reports how many.
- About half of Codex's token reports give a total without breaking it down by
  kind. Caprock counts that total as input, which is the unqualified rate — so
  for those turns the cost is an **upper bound**: any part of it that was really
  a cached read cost a tenth or less of what is shown.
- OpenAI bills the gpt-6 models for writing to their cache, at 1.25x input.
  Where Codex's transcript says how many tokens were written, they are priced
  so, once. Where it says none, any that were arrive as plain input, and the
  figure can be low by up to a quarter of that share.

**Codex's plan limits** sit on the Cost screen under Claude Code's, labelled as
Codex's: the 5-hour and weekly windows as Codex last wrote them into a session
transcript, with the time it wrote them. Which windows appear depends on the
plan — some ChatGPT plans have no 5-hour window. They are shown as measured and
never forecast.

**What is not there yet.** Caprock starts, types into and stops the Codex and
OpenCode sessions it started, in terminal tabs; DeepSeek Harness is read only,
and the task runner works with Claude Code alone. A session started outside
Caprock refreshes every few seconds rather than instantly, so the Home screen
lags a little behind it — the Cost and Lifetime screens are unaffected.

### Hermes Agent

Caprock reads [Hermes Agent](https://github.com/NousResearch/hermes-agent)'s
own database (`~/.hermes/state.db`), read-only, and starts Hermes in a
terminal tab from **New agent**. Every Hermes session — its CLI and TUI, and
the cron jobs and gateway chats that run with nobody watching — is on the same
screens, with Hermes's own cost figures, never re-priced: the Cost screen says
which part the provider reported and which part is Hermes's estimate, and
shows background runs apart, by source. Delegated subagents sit inside the
session that delegated them, counted once. Nothing is installed into Hermes.
Only Hermes's default profile is read. See [hermes.md](hermes.md).

### Cursor

Caprock reads [Cursor](https://cursor.com)'s Agent and Composer chats from the
editor's own database, read-only, with the cost Cursor itself recorded for
each chat and model; a chat Cursor recorded no cost for shows its tokens and
no price. It starts and continues `cursor-agent` from **New agent**, with the
model you type, and sees `cursor-agent` chats once you turn on Cursor's hooks
on the Cost screen — merged into `~/.cursor/hooks.json` beside anything
already there, and removable. The Cost screen also estimates how many tokens
Cursor sends on each request beyond what you typed, per model, beside Claude
Code's figure for the same model. See [cursor.md](cursor.md).

### Claude Code on DeepSeek

Caprock can also start Claude Code itself on DeepSeek's models, on your own
DeepSeek API key — free. Paste the key in Settings → Agents → *Subscriptions*, under
Claude Code; *New agent* and *Quick chat* then offer **DeepSeek · your API
key** in their *Subscription* picker. A session started on it runs in your
usual Claude Code setup, with DeepSeek's
[documented variables](https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code)
and your key set for that one process, so its model calls go to
`api.deepseek.com` instead of Anthropic and DeepSeek bills your key; your
claude.ai sign-in is not used and its plan limits do not apply.

- **What leaves the machine.** The session sends DeepSeek what Claude Code
  would otherwise send Anthropic: your prompts, the files it reads and tool
  output. Caprock itself sends nothing, and the key goes into that session's
  environment only — never its command line, the database or a log. *Remove
  key* in Settings takes it away for every new session.
- **What you see.** The session's card says *DeepSeek*, its model is
  DeepSeek's, and its cost is priced at DeepSeek Flash's off-peak list price
  (DeepSeek bills double in its weekday peak hours, so those turns read low).
  It is never counted against your Claude plan's 5-hour or weekly window.
- **Model.** Every session runs on DeepSeek Flash; the launcher's Claude
  model choice does not apply to it.
- **Not yet verified** against a funded DeepSeek account: the endpoint, the
  key and Claude Code's routing were checked live, but the model name
  DeepSeek reports back has not been seen, so if it is not `deepseek-flash`
  those turns show as unpriced rather than mispriced.

### Claude Code on OpenRouter

The same way, on your own OpenRouter key: paste it in Settings →
Agents → *Subscriptions* and pick **OpenRouter · your API key**. A session starts on
Claude through `openrouter.ai`; inside it, `/model` lists OpenRouter's other
models. Models other than Claude may fail on tools. Claude turns are priced
like Claude's own; other models show no price, and Settings counts those
turns as unpriced rather than guessing. The session sends OpenRouter what
Claude Code would otherwise send Anthropic; Caprock itself sends nothing.
