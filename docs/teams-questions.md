# Caprock Teams: questions before you install it

Caprock Teams is a server your company runs that shows what a team's
coding agents cost: Claude Code, Codex, OpenCode and [the others Caprock reads](agents.md),
by repository, branch, agent, model and merged pull request. It is free for up
to five developers. These are the questions people ask before they install such
a dashboard, with a direct answer and the limit of each. Caprock's developer
wrote this page. What the team sees, and what leaves a developer's computer, is
in [Caprock Teams](teams.md).

Every cost here is an estimate at API list prices. On a seat or a flat plan it
is what the same work would cost through the API, not your bill.

## How can I get a Slack alert before our Claude Code and Codex budget runs out?

Set one monthly amount in Caprock Teams, and it posts to your chat when the
month's estimated spend passes 75% of it and again at 100%. It takes an incoming
webhook from Slack, Microsoft Teams or Discord. It is a message only: no session
stops, and there is one amount for the whole team. To refuse calls at a budget,
use a gateway such as LiteLLM or the vendor's own spend limits.
[All the controls](https://caprock.dev/guides/control-developer-claude-code-spend/).

## Can I get a weekly report of our coding agent spend in Slack or Microsoft Teams?

Yes. Every Monday at 08:00 UTC Caprock Teams can post last week's spend
against the week before, the pull requests merged, their average cost and the
costliest repository. It names no person. There is one webhook, the hour is
fixed, and it sends no email. If you already export Claude Code's OpenTelemetry
to Grafana, you can build your own report there.

## How do I see what each pull request cost without giving a tool access to GitHub?

Caprock Teams reads merged pull request numbers and release tags from each
developer's own git, so its server needs no access to GitHub. Work that no
merged pull request holds is shown as not linked, and agents that run in CI are
not counted. [How cost per pull request is worked out](https://caprock.dev/guides/coding-agent-cost-per-repository/).

## Can it split the cost by agent, not only by model?

Yes, from server version 1.8.0. Team usage lists each agent, such as Claude Code
or Codex, with its cost, share, sessions and tokens, and lists the models the
same way.

## How do I find coding agents stuck in loops across a team?

Caprock Teams lists loops from every joined computer: the repository, the
agent, the tool, how many times it was called and what the re-reads cost. It
never shows the command, and it does not stop the session. To open a session and
read what the agent did, use a tracing tool such as
[Langfuse](https://caprock.dev/guides/langfuse-for-coding-agents/).

## What data does the dashboard take from a developer's laptop?

Usage counters: agent, model, tokens and cost by hour, with the repository
address, branch, folder name, Git email and commit hashes. Prompts, replies,
code, commands and full paths have no field in the report. A developer can hide
the email, branch or folder and exclude a repository.
If a developer confirms who they are in a teammate's shared session, a hash of
that session's link goes too. A memory or a rule goes only when the developer
proposes it, after seeing its whole text.
[Every field](https://caprock.dev/what-caprock-teams-records/).

## What does my employer see if I join?

Cost by repository, branch, agent and model, not your prompts, replies or code.
An admin also sees each joined computer, when it last reported, and the name the
admin wrote for it, if any.
Your Git email reaches the server unless you hide it, and an admin can turn on a
per-person view, which then puts a dated banner on every screen. Joining first
sums up what would be sent and asks. Once joined, `caprock team preview` shows
your next report in full.

## Is there an air-gapped way to track coding agent spend?

Caprock Teams runs air-gapped: the server sends no telemetry, looks for no
updates and checks its licence key offline. Three features call out, each only
if you turn it on: single sign-on, chat messages and Let's Encrypt certificates.
You bring new versions in yourself, and the laptops must reach the server.
Claude Code's OpenTelemetry export into your own collector is the way to build
it yourself.

## Which sign-in does it support: Okta, Entra ID, Google?

OpenID Connect with Okta, Microsoft Entra ID, Google Workspace, Keycloak, Auth0
and others, on the Business plan and up. Everyone who signs in that way is an
admin, and there is no SAML. A maintainer signs in with a personal token
instead. [Setup for each provider](https://caprock.dev/teams/single-sign-on/).

## Can developers see the team dashboard without admin rights?

Yes. An admin can turn on a view-only sign-in, on any plan. It opens Team usage
and the Work ledger, and no other screen. It is one token shared by the team,
not an account per person, and it does not work through single sign-on.

## Are there roles, and a log of who changed what?

Yes, from server version 1.10.0. An admin adds people on the Accounts screen,
each with a personal token and one of two roles. An admin does everything. A
maintainer sees the figures, keeps the rules and the team's memories, and
answers what developers propose; the server refuses them the machines, people,
accounts and settings screens. The audit log says who changed what on the
server, and when; the screen shows the newest 200 lines. A change made with the
shared admin token or through single sign-on is logged without a person's name.
Whoever runs the server can edit its database, the log included. It is a log of
changes on the server, not of what the coding agents did.

## Can a team share what its agents know, such as decisions and CLAUDE.md rules?

Yes, from server version 1.10.0 with Caprock 0.251.0 or later on the computers.
A developer proposes a memory, or picks rules from a repository's CLAUDE.md or
AGENTS.md with `caprock team rules import`. An admin or a maintainer approves,
edits or declines each one, and nothing reaches the team before that. Approved
rules go to agents when a session starts. Approved memories are found when an
agent searches. A developer can turn receiving off.
[What the team shares](teams.md#memories-the-team-shares).

## Can the server push rules to every developer's agents, and is that a risk?

Yes, and it is a risk to weigh. An admin or a maintainer can write text rules
that developers' agents get when a session starts, so whoever holds the admin
token or an account's can instruct agents that run commands. Guard both like a
deploy key. A developer can read the rules or turn receiving off. For settings
a developer cannot override, use
[Claude Code's managed settings](https://caprock.dev/guides/claude-code-managed-settings/).

## How do I delete a developer's data and set how long it is kept?

An admin sets the retention in days, and older reports are deleted hourly.
Removing a machine, or a developer running `caprock team leave`, deletes that
computer's usage data and its proposals at once. A memory the team approved
stays, without a name, until someone deletes it. With no retention set, reports
are kept. Daily backup copies, where they are on, hold deleted data until they
are replaced: 14 days as installed.

## What server do I need, and does it need a database?

One Linux machine the laptops can reach over HTTPS, and no database server: it
is a single binary with one SQLite file. The documents suggest 1 CPU and 512 MB
of memory to start with, an estimate rather than a measurement. It runs as one
instance, never two copies.

## How do I deploy it on AWS, Google Cloud or Azure with Terraform?

The archive holds Terraform modules for AWS ECS on Fargate, for a virtual
machine on AWS, Google Cloud or Azure, and for the Helm chart on any cluster.
OpenTofu works too. It needs storage that stays and one running copy, so Cloud
Run, App Runner and Lambda do not fit.

## Can I run it with Docker Compose?

Yes. Load the image from the archive, run `init` once to get the admin and team
tokens, then start it, with Let's Encrypt or behind your own HTTPS proxy. The
image is not in a public registry, and the download link needs a work email.
[Get the free server](https://caprock.dev/teams/).

## Does it work with Argo CD or Flux, Vault and OpenShift?

Yes. Argo CD and Flux can deploy its Helm chart from your Git or your registry.
The chart takes an existing Secret or the External Secrets Operator, Vault
included, and detects OpenShift. It is one pod only, and you push the image to
your own registry first. [Running it on Kubernetes](https://caprock.dev/teams/kubernetes/).

## Does it work with an internal certificate authority, a VPN and a proxy?

Yes. Laptops accept your company's certificate authority through `--ca-file` and
honour `HTTPS_PROXY`, and an internal name is fine if the certificate names it.
A sign-in proxy in front of the server must let `/team/v1/` and `/healthz`
through.

## How do I back it up and restore it?

Docker Compose, the systemd unit, Ansible and the Terraform modules for ECS and
virtual machines make a daily copy and keep 14. On Kubernetes you turn it on: a
job in the Helm chart, or one setting with the plain manifests. To restore, stop
the server, run `caprock-teams restore` and start it again. Move the copies off
the machine, or use disk snapshots.

## How much does it cost for 5, 40, 100 or 250 developers?

Free for up to five developers, $299 a month for up to 25, $499 for up to 50,
$999 for up to 100 and $1,999 for up to 250. A year costs ten months. You run
the server, so hosting is extra. The trial takes a work email and no card.
[Every size](https://caprock.dev/pricing/).

## How are seats counted when a developer has two computers?

By developer, not by computer: one person's machines count once when the second
joins with `--same-as` (Caprock 0.228.0 or later), and only people who reported or
joined in the last 30 days count.

## What happens to our data if the licence runs out?

Nothing is deleted. After the paid date it works in full for 30 more days, or 3
for a trial key, then falls back to free use. With more than five active
developers the reports then narrow to the last 7 days and the first rows of each
table until a new key is entered. Single sign-on stops; the admin token still
works. Collection and deletion keep working.

## When something else fits better

- **You want calls refused at a budget:** a gateway such as [LiteLLM](https://caprock.dev/guides/litellm-claude-code-team/), or the vendor's own limits.
- **You want prompts and full traces:** [Langfuse](https://caprock.dev/guides/langfuse-for-coding-agents/), hosted or on your own server.
- **You do not want to run a server:** a hosted tool. Caprock Teams has no hosted version.
- **Your agents run mostly in CI or a vendor's cloud:** Caprock reads sessions on joined computers and does not see those.
