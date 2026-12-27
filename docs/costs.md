# Costs and limits

What each project cost, what a long context costs, how to stop at a limit, and the weekly report.

## What each project cost

The **Cost** screen has it by project, model and day; Home shows one agent at a time or all of them. In a terminal:

```bash
caprock cost                       # each project, the last 30 days
caprock cost --by day --since 7d   # or by session, agent, model
caprock cost --by pr               # each pull request
```

Both are estimates at API list prices, not a bill. [All of the command's options](command-line.md#what-did-it-cost) ·
[What each pull request cost](cost-per-pull-request.md)

**Your limits in the menu bar.** The desktop app's menu bar item on macOS (the tray on Windows and Linux) lists how much of
your Claude and Codex 5-hour and weekly limits is used and when each resets. On a Mac, a Claude limit that is 80% used also
shows beside the icon.

## What your context is costing you

![The context tax: what the next call costs at the current context, and what that adds up to](context-tax.gif)

Every call re-sends the whole conversation before it does anything. You pay for
that on every call, and it grows as the session does — so the 300th call in a
long session costs real money before it has run.

Caprock puts the price where you are already looking. A running session says
what its **next call** costs at the context it is carrying. The lifetime
breakdown says what that has come to. On the machine this was recorded on, it
is 79% of the bill.

The number is exact, not modelled: the context of every call comes from the
token counts Claude Code itself records, priced per model from the pricing
table. Calls that arrive without a way to attach them to the turn that paid for
them are excluded and counted, so a figure is never quietly short.

## Spend controls, Gemini and the weekly report

The desktop app is free for individuals, Apache-2.0, with no licence key —
including these features, which act on what you are looking at. Caprock Teams
is free for up to five developers; optional cloud services have their own plans.

**A daily cap.** Pass a number you set, and Caprock pauses the sessions it
started — paused, not killed, and never a session you started yourself. Built.

**A stop at the plan limit.** On Pro or Max, what runs out is Claude's 5-hour
or weekly window, not dollars. When either passes the share you pick in
Settings (90% until you change it; or off), Caprock pauses the Claude Code
sessions it started, names them in a notice with the reset time, and resumes
them after the window resets — nobody has to type "continue". Resume one
yourself and it is left alone until the next window. Sessions you started
yourself are never touched, and Caprock never pauses on figures more than ten
minutes old. The figures come from Caprock's status line in
Claude Code (Settings → Agents → *Status line*, or `caprock statusline
install`). With the stop off, the 90% alert on Home stays as it is.

**Ask Gemini about your numbers, on your own key.** A second model inside
Caprock, billed to you by Google at their prices. Get a key from
[Google AI Studio](https://aistudio.google.com/apikey) and either export
`GEMINI_API_KEY` before `caprock up`, or paste it into the field on the Cost
screen. An exported variable wins; a pasted key is written to the config file
with owner-only permissions and never leaves the machine or comes back out of
the API.

On the Cost screen, a question carries today's and
the week's spend, top projects and models — so the answers are about your
machine; your prompts, replies, and tool output are never sent. A question costs
about 0.04 cents on Flash Lite and 1 cent on Pro, priced before you spend it.
Built.

**A weekly report** of what moved — spend, the projects that drove it, and
what changed against the median of the last four weeks — sent to your own
Telegram bot.
The first report of each month ends with one line about Caprock for Teams and a link to
its page; a computer that has joined a Teams server does not get it.

**A work report to show whoever pays.** *Work report* on the Pipeline makes one
page about the last 7, 30 or 90 days: how many pull requests your agents
worked on were merged, what one cost on average, by repository and agent, and
how much of the spend is tied to no pull request. Costs are estimates at API
list prices, not a bill. Untick any repository, or the pull request titles,
and it is out of the page and its totals; then copy it, save it as a picture,
or copy it as text. It is made on your computer and sent nowhere. Pull
requests are counted for repositories on GitHub. When an agent in the cloud
opened one, its row says *+ cloud* and a note says its cost is higher than shown.

**Where each tool failed.** On Lifetime a tool's row opens into its calls
grouped by what they were about — Bash by command, Read and Edit by file,
WebFetch by domain — with the output, failure rate and a trend per group.

Also free, with no cap: as many Claude Code and Codex sign-ins as you use, your
own coding agents added by command, talking to your agents from Telegram, and
Second Brain.
