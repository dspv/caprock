# Caprock for Teams

Caprock for Teams is a self-hosted dashboard of what a team's coding agents
cost: per repository, branch, merged pull request and release, across every
developer's computer that joins, on a server the team runs. It counts Claude
Code, Codex, OpenCode and the other agents Caprock reads, whichever way the
company pays: API keys, seats, Bedrock or Vertex. Every figure is an estimate at
API list prices, not a bill.

- **Product page:** [caprock.dev/teams](https://caprock.dev/teams/)
- **Installing the server:** [caprock.dev/teams/install](https://caprock.dev/teams/install/)
- **Plans and prices:** [caprock.dev/pricing](https://caprock.dev/pricing/)

## What the team sees

- **What each merged pull request and release cost**, with the commits the
  sessions behind it made, whichever agent ran them. Spend no merged pull
  request holds is shown as *not linked*, not hidden.
- **Cost per repository, branch, model and day**, added up from the same
  sessions each developer sees in their own Caprock.
- **Loops**: which repository, which agent, which tool and how many calls, on
  every joined computer.
- **Every computer that joined** and when it last reported.

**The unit is the work, not the person** ([ADR-088](08-decisions.md)). Reports
go by repository, pull request and release. A per-person view is a switch, off
by default, because a tool that *can* rank people is treated as one that does,
by works councils in law and by developers in practice, and a ranked developer
games the number.

## How it works

- **On each developer's computer: Caprock**, free and open source. `caprock team join` connects it to the server with the address and token the team gave out;
  the token is traded once for a secret of that computer's own. A computer that
  has not joined runs, shows and sends nothing of Teams.
- **On the team's side: one server**, a single binary or a Docker image with one
  SQLite file, behind the company's VPN or single sign-on. It needs no access to
  developers' computers, to GitHub or to Caprock.
- **Reports** go from each computer straight to that server, every five minutes
  while agents work. Merged pull requests and release tags are read from the
  developer's own git, with no GitHub token.
- **Rules** the team writes on the server reach the agents on each computer
  while that computer's *Receive* switch is on.

The server is a commercial product, not open source. The laptop's half is in
this repository: `internal/team`, `caprock team` and the contract
`teamapi` ([03-contracts.md § Teams channel](03-contracts.md#teams-channel),
[ADR-120](08-decisions.md)).

## What leaves a laptop

Usage figures: per session and hour, the agent, model, tokens, estimated cost
and loop alerts by tool name, with the repository, branch, folder name, commit
hashes, merged pull request numbers and the developer's Git email. The full list
is in [SECURITY.md](../SECURITY.md). A developer can send the branch and folder
name hashed, leave the email out, or exclude a repository.

**Never prompts, replies, code, commands or tool output.** That is not a setting:
the report has no field for them, so a misconfiguration cannot leak one. `caprock team preview` prints the next report byte for byte before it is sent, and
nothing goes to Caprock.

## Self-hosted only

The team installs the server on a machine it controls. A hosted version would
mean sending what developers' agents do to us; a tool that reads every
transcript on a developer's disk is installed because it does not do that.

## Free and paid

| Caprock, for one person (free, Apache-2.0) | Caprock for Teams                     |
| ------------------------------------------ | ------------------------------------- |
| Your computers, all your sessions          | Every developer's computer that joins |
| Your cost, your repositories               | Cost per repository, PR and release   |
| Your loop alerts                           | Loops across the team                 |

A team feature is never carved out of the free product to create a reason to pay
([ADR-021](08-decisions.md)). What is paid is the sum across the team.

Teams is free for up to 5 developers. Above that it is a flat price by how many
developers the server serves, never a share of AI spend:
[caprock.dev/pricing](https://caprock.dev/pricing/).

## What it does not do

- **It does not stop anyone's session.** It shows where the money goes; killing
  a colleague's work from a dashboard gets a tool banned rather than adopted.
  Caps stay with the vendor's spend limits.
- **It does not run tasks across computers.** The task runner works on one
  developer's machine.
- **It does not see sessions in a vendor's cloud or in CI**, only on computers
  Caprock is installed on.

## Not a secret store

Caprock, for one person or a team, does not offer to keep a user's keys. Today a
bug in Caprock shows a wrong number, and with a vault a bug in Caprock leaks
credentials. It would also mean competing with 1Password, Vault and the OS
keychain, tools that do nothing else, and would put every buyer's security
review in front of a two-person product. Helping someone not leak a key is a
feature; taking custody of it is a different company.

The one exception is a key for a call Caprock itself makes, such as the user's
own Gemini key: stored on the machine, never read back over HTTP
([ADR-025](08-decisions.md)).
