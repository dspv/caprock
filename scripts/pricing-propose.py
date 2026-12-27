#!/usr/bin/env python3
"""Turn pricing-watch findings into a proposed change to the price table.

    python3 scripts/pricing-watch.py --save findings.json
    python3 scripts/pricing-propose.py findings.json             # edit the working tree
    python3 scripts/pricing-propose.py findings.json --push      # commit it to pricing/proposal

It writes what a person used to type: a row for a model the vendor's page
prices and the table lacks, a dated row for a price that changed (the old row
gets `until`, history is not restated), the note with the page and the date
(CLAUDE.md rule 6), the `version` bump, a correction for turns priced at the
old figure since the change, the changelog fragment, and the model picker's
line when a newer Claude model of a family appears.

It never decides a doubtful case. A price from a page that is not the model's
vendor's, one that looks misread, an announced future price, a context window
that differs: each is listed under "Left to do by hand". And it never merges:
the branch is a proposal, and a person checks it against the page.

--push commits to the branch `pricing/proposal` and prints one line of
markdown for the issue. It opens no pull request: GitHub runs no CI on one
opened with the workflow's token, and the repository does not let Actions
open them. The commit message is written to be the pull request's text. The
branch is left alone while a pull request from it is open, or when it holds a
person's commits. Stdlib only.
"""

from __future__ import annotations

import argparse
import copy
import datetime as dt
import hashlib
import json
import pathlib
import re
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
BRANCH = "pricing/proposal"
BOT_EMAIL = "41898280+github-actions[bot]@users.noreply.github.com"
FIELDS = ("input", "cache_write_5m", "cache_write_1h", "cache_read", "output")

# Vendors whose pages list no cache write because they bill it as input; the
# others that list none (OpenAI's older models, Google, Cursor) charge nothing
# extra, and the table carries 0 (pricing.json notes).
WRITE_IS_INPUT = ("deepseek", "minimax", "kimi")

# A price more than this many times another is read as a parsing slip, not news.
JUMP = 5.0

_ID = re.compile(r"[a-z0-9][a-z0-9.\-]{1,60}")
_DISPLAY = re.compile(r"[A-Za-z0-9][A-Za-z0-9 .()+\-]{1,60}")
_OVER = re.compile(r"(?:over|above|>)\s*(\d[\d,]*)\s*(k)?\b", re.I)


def money(v: float) -> str:
    s = f"{v:.4f}".rstrip("0").rstrip(".")
    return "$" + (s if "." not in s or len(s.split(".")[1]) >= 2 else s + "0")


def figures(row: dict) -> str:
    return "/".join(money(row[f]) for f in FIELDS)


def plain(text: str) -> str:
    """A page's own words, safe to put in a commit message: one line, no
    mention, no link, no markup."""
    return " ".join(re.sub(r"[^A-Za-z0-9 .,:;$%()/\-]", " ", text).split())[:200]


def day_before(day: str) -> str:
    return (dt.date.fromisoformat(day) - dt.timedelta(days=1)).isoformat()


def number(v) -> float | None:
    if isinstance(v, bool) or not isinstance(v, (int, float)):
        return None
    return float(v)


def filled(source: str, prices: dict) -> dict:
    """The page's prices with the columns it does not list filled in as the
    table's other rows from that vendor carry them."""
    p = {f: number(prices.get(f)) for f in FIELDS}
    for f in ("cache_write_5m", "cache_write_1h"):
        if p[f] is None:
            p[f] = p["input"] if source in WRITE_IS_INPUT else 0.0
    return p


def doubt(p: dict) -> str:
    """Why these prices should not be entered unseen, or ""."""
    if p["input"] is None or p["output"] is None:
        return "the page gives no input or output price"
    if p["cache_read"] is None:
        return "the page gives no cache read price"
    if p["input"] <= 0 or p["output"] <= 0:
        return "the page lists it at no charge"
    if p["output"] < p["input"] or p["cache_read"] > p["input"] or max(p[f] for f in FIELDS) > 1000:
        return "the figures do not look like a price list"
    for f in ("cache_write_5m", "cache_write_1h"):
        if p[f] and not p["input"] <= p[f] <= 3 * p["input"]:
            return "the cache write price does not fit the input price"
    return ""


def threshold(item: dict, table: dict) -> tuple:
    """(tokens, stated): the prompt size a higher tier starts above. OpenAI's
    table says only "long context", so there the threshold every other row of
    that vendor carries is used, and said to be."""
    for text in item.get("tier_text") or []:
        m = _OVER.search(text)
        if m:
            return int(m.group(1).replace(",", "")) * (1000 if m.group(2) else 1), True
    vendor = item["model"].split("-")[0] + "-"
    seen = {t["above_prompt_tokens"] for r in table["models"] if r["id"].startswith(vendor)
            for t in r.get("tiers") or []}
    return (seen.pop(), False) if len(seen) == 1 else (None, False)


def family(mid: str) -> str:
    """The id up to its first version number: "claude-opus-", "gpt-"."""
    m = re.match(r"[a-z\-]+?-(?=\d|[a-z]\d)", mid)
    return m.group(0) if m else mid.split("-")[0] + "-"


def place(rows: list, mid: str) -> int:
    """Where a new model goes: before the first row of its family, else of its
    vendor, else last. Order means nothing to the lookup, only to a reader."""
    for prefix in (family(mid), mid.split("-")[0] + "-"):
        for n, r in enumerate(rows):
            if r["id"].startswith(prefix):
                return n
    return len(rows)


def title(mid: str, display: str) -> str:
    """The name as the table writes it: "GPT-6.3 Astra", "Kimi K3.2 Flash".
    OpenAI's and Kimi's pages give only the id, MiniMax's joins with "-"."""
    if display.lower() != mid:
        return display if _DISPLAY.fullmatch(display) else mid
    vendor, _, rest = mid.partition("-")
    words = [w[:1].upper() + w[1:] for w in rest.split("-")]
    if vendor == "gpt":
        name = " ".join(w.lower() if w in ("Mini", "Nano") else w for w in words)
        return "GPT-" + name.replace(" Codex", "-Codex")
    return " ".join([{"minimax": "MiniMax", "deepseek": "DeepSeek"}.get(vendor, vendor.capitalize())] + words)


def first_seen(mid: str, prices: dict, today: str, previous: dict | None) -> str:
    """The day a changed price starts. The watch reads the pages daily, so it
    is the first day that showed the new one: today, or the day an earlier
    proposal, not merged yet, already gave the same price."""
    rows = [r for r in (previous or {}).get("models", []) if r["id"] == mid]
    if len(rows) >= 2 and rows[-2].get("until") and all(rows[-1][f] == prices[f] for f in FIELDS):
        return (dt.date.fromisoformat(rows[-2]["until"]) + dt.timedelta(days=1)).isoformat()
    return today


def propose(table: dict, found: dict, previous: dict | None = None):
    """(new table, added, changed, by_hand) from the findings. `added` and
    `changed` are what entered the table; `by_hand` is why the rest did not."""
    new = copy.deepcopy(table)
    today = found["checked"]
    dt.date.fromisoformat(today)
    f = found["findings"]
    added, changed, by_hand = [], [], []

    def skip(item, why):
        mid = item["model"] if _ID.fullmatch(item["model"]) else plain(item["model"])
        by_hand.append({"model": mid, "why": why})

    ordered = sorted(f["missing"], key=lambda i: not i.get("owned"))  # the vendor's page first
    for i in ordered:
        mid = i["model"]
        if any(r["id"] == mid for r in new["models"]):
            continue  # entered from the vendor's page above
        if not _ID.fullmatch(mid):
            skip(i, "its id does not look like a model id")
            continue
        if not i.get("owned"):
            skip(i, "no row, and the vendor's own page does not price it")
            continue
        p = filled(i["source"], i["page"])
        why = doubt(p)
        if why:
            skip(i, f"no row: {why}")
            continue
        row = {"id": mid, "display": title(mid, i["display"]), **p, "context_window": int(number(i.get("context_window")) or 0)}
        unsure = []
        if not row["context_window"]:
            unsure.append("the context window is not stated, so 0")
        tier = i.get("tier_prices") or {}
        if tier:
            t = filled(i["source"], tier)
            above, stated = threshold(i, table)
            if above is None or doubt(t):
                skip(i, "no row: its higher price for long prompts could not be read")
                continue
            row["tiers"] = [{"above_prompt_tokens": above, **t}]
            if not stated:
                unsure.append(f"the {above:,}-token threshold is the vendor's other rows'")
        new["models"].insert(place(new["models"], mid), row)
        added.append({"row": row, "url": i["url"], "unsure": unsure})

    for i in f["changed"]:
        mid = i["model"]
        at = [n for n, r in enumerate(new["models"]) if r["id"] == mid]
        if not i.get("owned"):
            skip(i, "the price differs on a page that is not the model's vendor's")
            continue
        if not at or new["models"][at[-1]].get("until"):
            skip(i, "the price differs and the table already holds a dated change")
            continue
        old = new["models"][at[-1]]
        p = {k: number(i["page"].get(k)) for k in FIELDS}
        for k in ("cache_write_5m", "cache_write_1h"):
            if p[k] is None:  # not listed: keep its relation to input
                p[k] = p["input"] if p["input"] is not None and old[k] == old["input"] else old[k]
        p = {k: old[k] if v is None else v for k, v in p.items()}
        row = {**copy.deepcopy(old), **p}
        why = doubt(p)
        tier = i.get("tier_prices") or {}
        if old.get("tiers"):
            if not tier or len(old["tiers"]) != 1:
                why = why or "its price for long prompts could not be read"
            else:
                top = row["tiers"][0]
                for k in FIELDS:
                    v = number(tier.get(k))
                    if v is not None:
                        top[k] = v
                    elif old["tiers"][0][k] == old["tiers"][0]["input"]:
                        top[k] = top["input"]
                why = why or doubt(top)
        jumps = [k for k in FIELDS if old[k] and not 1 / JUMP <= row[k] / old[k] <= JUMP]
        if why or jumps:
            skip(i, "the price differs: " + (why or f"{jumps[0]} went from {money(old[jumps[0]])} "
                                             f"to {money(row[jumps[0]])}, which looks misread"))
            continue
        since = first_seen(mid, p, today, previous)
        before = {k: v for k, v in old.items() if k != "until"}
        at_until = {**before}
        tiers = at_until.pop("tiers", None)
        at_until["until"] = day_before(since)
        if tiers:
            at_until["tiers"] = tiers
        new["models"][at[-1]:at[-1] + 1] = [at_until, row]
        new["corrections"].append({"model": mid, "from": since, "reason":
                                   f"The vendor's page showed {figures(row)} instead of {figures(before)} "
                                   f"from {since}; earlier tables priced those turns at the old figures."})
        changed.append({"row": row, "old": before, "since": since, "url": i["url"]})

    for i in f["collision"]:
        skip(i, f"no row of its own, priced as {i['row']}")
    for i in f["dated"]:
        skip(i, "a dated price the table does not have: " + plain("; ".join(i["announced"])))
    for i in f["context"]:
        skip(i, f"context window {int(i['table']):,} in the table, {int(i['page']):,} on the page")

    if added or changed:
        day, _, n = table["version"].partition(".")
        new["version"] = f"{today}.{int(n) + 1 if day == today else 1}"
        new["fetched_at"] = today
        new["notes"].insert(0, note(new["version"], today, added, changed))
    return new, added, changed, by_hand


def note(version: str, today: str, added: list, changed: list) -> str:
    out = [f"{version} was prepared by the pricing-watch job and checked by the person who merged it. "
           f"Pages read on {today}; input / 5m cache write / 1h cache write / cache read / output per 1M."]
    for a in added:
        r = a["row"]
        s = f"{r['id']} from {a['url']}: {figures(r)}"
        for t in r.get("tiers", []):
            s += f", and {figures(t)} for prompts over {t['above_prompt_tokens']:,} tokens"
        if r["context_window"]:
            s += f", context window {r['context_window']:,}"
        out.append(s + "".join(f"; {u}" for u in a["unsure"]) + ".")
    if added:
        out.append("No correction for a new row: its turns were unpriced, not mispriced (PriceUnpriced).")
    for c in changed:
        s = f"{c['row']['id']} from {c['url']}: {figures(c['old'])} until {day_before(c['since'])}, then {figures(c['row'])}"
        for t in c["row"].get("tiers", []):
            s += f" ({figures(t)} over {t['above_prompt_tokens']:,} tokens)"
        out.append(s + f"; {c['since']} is the first daily read that showed it.")
    return " ".join(out)


def written(new: dict, raw: str) -> str:
    """The table as text, each line that did not change as `raw` has it: the
    notes spell a dash both as itself and as an escape, and a diff that
    respells them hides the one that matters."""
    def spelled(line):
        return "".join(c if c.isascii() else json.dumps(c)[1:-1] for c in line)

    kept = {spelled(line): line for line in raw.splitlines()}
    return "\n".join(kept.get(line, line) for line in json.dumps(new, indent=2).splitlines()) + "\n"


# ---------------------------------------------------------------- the model picker

_ENTRY = r"^  \['claude-{fam}-([0-9\-]+)', '[A-Za-z]+ [0-9.]+ · "


def picker(text: str, added: list) -> tuple:
    """(claudeModels.ts with each family's line moved to its newest new model,
    the ids it now offers)."""
    offered = []
    for a in added:
        m = re.fullmatch(r"claude-(fable|opus|sonnet|haiku)-(\d{1,2}(?:-\d{1,2})?)", a["row"]["id"])
        if not m:
            continue
        fam, version = m.groups()
        line = re.search(_ENTRY.format(fam=fam), text, re.M)
        key = lambda v: [int(x) for x in v.split("-")]  # noqa: E731
        if not line or key(line.group(1)) >= key(version):
            continue
        text = text[:line.start()] + (f"  ['claude-{fam}-{version}', '{fam.capitalize()} "
                                      f"{version.replace('-', '.')} · ") + text[line.end():]
        offered = [o for o in offered if not o.startswith(f"claude-{fam}-")] + [a["row"]["id"]]
    return text, offered


# ---------------------------------------------------------------- words


def names(items: list) -> str:
    n = [i["row"]["display"] for i in items]
    return n[0] if len(n) == 1 else ", ".join(n[:-1]) + " and " + n[-1]


def wrap(text: str, indent: str = "") -> str:
    out, line = [], ""
    for w in text.split():
        if line and len(line) + 1 + len(w) > 76:
            out.append(line)
            line = indent + w
        else:
            line = f"{line} {w}" if line else w
    return "\n".join(out + [line])


def fragment(added: list, changed: list, offered: list) -> str:
    out = ["---", "kind: Fixed", "---"]
    for a in added:
        r = a["row"]
        out.append(wrap(f"- **pricing:** {r['display']} has its price ({money(r['input'])} input, "
                        f"{money(r['output'])} output, {money(r['cache_read'])} cached input per 1M), so its "
                        "turns are no longer unpriced."
                        + (" New sessions offer it." if r["id"] in offered else ""), "  "))
    for c in changed:
        r, o = c["row"], c["old"]
        out.append(wrap(f"- **pricing:** {r['display']} costs {money(r['input'])} input and "
                        f"{money(r['output'])} output per 1M since {c['since']} (before: {money(o['input'])} "
                        f"and {money(o['output'])}); turns since then are priced again.", "  "))
    return "\n".join(out) + "\n"


def message(added: list, changed: list, by_hand: list, offered: list, digest: str) -> str:
    head = "fix(pricing): " + " and ".join(
        w for w in (added and f"price {names(added)}", changed and f"new price for {names(changed)}") if w)
    if len(head) > 72:
        head = f"fix(pricing): {len(added)} new and {len(changed)} changed model prices"
    out = [head, "", "Prepared by the pricing-watch job from the vendors' pages.",
           "Input / 5m write / 1h write / cache read / output per 1M:", ""]
    for a in added:
        out.append(f"- new: {a['row']['id']} {figures(a['row'])}")
        out += [f"  {a['url']}"] + [f"  not sure: {u}" for u in a["unsure"]]
    for c in changed:
        out.append(f"- changed since {c['since']}: {c['row']['id']} {figures(c['old'])} -> {figures(c['row'])}")
        out.append(f"  {c['url']}")
    out += ["", "Before merging:", "", "- compare each figure with its page"]
    if offered:
        out += [f"- run `claude --model {o} -p hi`" for o in offered]
        out += ["- if it answers, update REAL_CLAUDE_MODELS in",
                "  ui/src/components/SpawnDialog.test.tsx: that test fails until then",
                "- add its default effort in internal/agentcat/effort.go"]
    if by_hand:
        out += ["", "Left to do by hand:", ""] + [f"- {b['model']}: {b['why']}" for b in by_hand]
    return "\n".join(out) + f"\n\nPricing-Proposal: {digest}\n"


# ---------------------------------------------------------------- git


def run(root: pathlib.Path, *cmd: str) -> str:
    return subprocess.run(cmd, cwd=root, check=True, capture_output=True, text=True).stdout


def branch_state(root: pathlib.Path) -> tuple:
    """(tip sha or "", why the branch must be left alone or "")."""
    if not run(root, "git", "ls-remote", "--heads", "origin", BRANCH).strip():
        return "", ""
    run(root, "git", "fetch", "-q", "origin", f"+refs/heads/{BRANCH}:refs/remotes/origin/{BRANCH}")
    tip = run(root, "git", "rev-parse", f"refs/remotes/origin/{BRANCH}").strip()
    prs = json.loads(run(root, "gh", "pr", "list", "--head", BRANCH, "--state", "all",
                         "--json", "number,state,headRefOid"))
    for pr in prs:
        if pr["state"] == "OPEN":
            return tip, f"#{pr['number']} is open from it"
    finished = any(pr["headRefOid"] == tip for pr in prs)
    if not finished and run(root, "git", "log", "-1", "--format=%ae", tip).strip() != BOT_EMAIL:
        return tip, "it holds a person's commits"
    return tip, ""


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("findings", help="the file pricing-watch.py --save wrote")
    ap.add_argument("--push", action="store_true", help=f"commit to {BRANCH} and push it")
    ap.add_argument("--repo-url", default="https://github.com/dspv/caprock")
    ap.add_argument("--root", default=str(ROOT), help="the checkout to edit")
    args = ap.parse_args(argv)
    root = pathlib.Path(args.root)
    link = f"[{BRANCH}]({args.repo_url}/compare/master...{BRANCH}?expand=1)"

    tip, previous, old_digest = "", None, ""
    if args.push:
        tip, leave = branch_state(root)
        if leave:
            print(f"The proposal branch {link} was left as it is: {leave}.")
            return 0
        if tip:
            previous = json.loads(run(root, "git", "show", f"{tip}:pricing/pricing.json"))
            m = re.search(r"^Pricing-Proposal: (\w+)$", run(root, "git", "log", "-1", "--format=%B", tip), re.M)
            old_digest = m.group(1) if m else ""

    path = root / "pricing" / "pricing.json"
    raw = path.read_text(encoding="utf-8")
    table = json.loads(raw)
    found = json.loads(pathlib.Path(args.findings).read_text(encoding="utf-8"))
    new, added, changed, by_hand = propose(table, found, previous)
    if not added and not changed:
        print("No change is proposed: " + ("nothing drifted." if not by_hand else
              "; ".join(f"`{b['model']}`: {b['why']}" for b in by_hand) + "."))
        return 0
    # What is proposed and on top of which table; the day it was read is not in it.
    digest = hashlib.sha256(json.dumps([table["version"], [a["row"] for a in added],
                                        [c["row"] for c in changed]], sort_keys=True).encode()).hexdigest()[:16]
    ready = (f"**A change is ready:** {link}, one commit; *Create pull request* there takes its text from it. "
             "Compare the figures with the pages before merging.")
    if digest == old_digest:
        print(ready)
        return 0

    models_ts = root / "ui" / "src" / "lib" / "claudeModels.ts"
    text, offered = picker(models_ts.read_text(encoding="utf-8"), added)
    path.write_text(written(new, raw), encoding="utf-8")
    models_ts.write_text(text, encoding="utf-8")
    entry = root / "changes" / "unreleased" / f"pricing-{new['version'].replace('.', '-')}.md"
    entry.write_text(fragment(added, changed, offered), encoding="utf-8")
    msg = message(added, changed, by_hand, offered, digest)
    if not args.push:
        print(msg)
        return 0
    run(root, "git", "checkout", "-q", "-B", BRANCH)
    run(root, "git", "add", str(path), str(models_ts), str(entry))
    run(root, "git", "-c", "user.name=github-actions[bot]", "-c", f"user.email={BOT_EMAIL}",
        "commit", "-q", "-m", msg)
    run(root, "git", "push", "-q", f"--force-with-lease=refs/heads/{BRANCH}:{tip}", "origin", f"HEAD:refs/heads/{BRANCH}")
    print(ready)
    return 0


if __name__ == "__main__":
    sys.exit(main())
