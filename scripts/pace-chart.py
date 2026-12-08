#!/usr/bin/env python3
"""Draw the README's pace chart: merged pull requests and releases per month.

Measures, per calendar month:
  - releases: tags matching v* by creator date (`git for-each-ref`);
  - merged pull requests: `mergedAt` of every merged PR (`gh pr list`).

Writes two hand-built SVGs, the README's light/dark pair:
  docs/readme/pace.svg        (dark, the <img> default)
  docs/readme/pace-light.svg  (light, the prefers-color-scheme: light source)

Usage:
  python3 scripts/pace-chart.py                 # asks gh for the merged PRs
  python3 scripts/pace-chart.py prs.json        # a saved `gh pr list --json mergedAt`
  python3 scripts/pace-chart.py --today 2026-12-09 [prs.json]

The current month is drawn hatched and labelled as partial. Stdlib only.
"""

import datetime as dt
import json
import os
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REPO = "dspv/caprock"
OUT_DIR = os.path.join(ROOT, "docs", "readme")

SANS = "system-ui, -apple-system, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif"
MONO = "ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', monospace"

# Surfaces and inks follow docs/readme/contribute*.svg and ui/src/design/tokens.css;
# the bars use the app's ok green (pull requests) and amber accent (releases).
THEMES = {
    "dark": {
        "bg": "#212221",
        "border": "#3e3f3e",
        "grid": "#2f302f",
        "fg": "#e3e1db",
        "muted": "#b0aea7",
        "faint": "#97958e",
        "prs": "#4fbf6b",
        "rel": "#feb157",
    },
    "light": {
        "bg": "#ffffff",
        "border": "#e6e2db",
        "grid": "#efece6",
        "fg": "#24211c",
        "muted": "#5f5a51",
        "faint": "#6c675e",
        "prs": "#2e9e4f",
        "rel": "#c27a12",
    },
}

MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun",
          "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]
MONTHS_LONG = ["January", "February", "March", "April", "May", "June", "July",
               "August", "September", "October", "November", "December"]


def git(*args):
    return subprocess.run(["git", "-C", ROOT, *args], check=True,
                          capture_output=True, text=True).stdout


def tag_dates(today):
    out = git("for-each-ref", "--format=%(creatordate:short)", "refs/tags/v*")
    days = [dt.date.fromisoformat(line.strip()) for line in out.splitlines() if line.strip()]
    return [d for d in days if d <= today]


def pr_dates(path, today):
    if path:
        with open(path, encoding="utf-8") as f:
            rows = json.load(f)
    else:
        raw = subprocess.run(
            ["gh", "pr", "list", "--repo", REPO, "--state", "merged",
             "--limit", "5000", "--json", "mergedAt"],
            check=True, capture_output=True, text=True).stdout
        rows = json.loads(raw)
    days = [dt.date.fromisoformat(r["mergedAt"][:10]) for r in rows if r.get("mergedAt")]
    return [d for d in days if d <= today]


def first_commit_date():
    out = git("log", "--reverse", "--format=%cs", "HEAD")
    return dt.date.fromisoformat(out.splitlines()[0].strip())


def month_keys(start, end):
    keys, y, m = [], start.year, start.month
    while (y, m) <= (end.year, end.month):
        keys.append((y, m))
        y, m = (y + 1, 1) if m == 12 else (y, m + 1)
    return keys


def count(days, keys):
    c = {k: 0 for k in keys}
    for d in days:
        k = (d.year, d.month)
        if k in c:
            c[k] += 1
    return [c[k] for k in keys]


def esc(s):
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


def nice_max(v):
    for step in (10, 20, 25, 50, 100, 200, 250, 500, 1000):
        top = -(-v // step) * step
        if top / step <= 5:
            return top, step
    return v, v


def bar_path(x, y, w, h, r):
    """A bar with rounded top corners, square on the baseline."""
    r = min(r, h, w / 2)
    return (f"M{x:.1f},{y + h:.1f} V{y + r:.1f} Q{x:.1f},{y:.1f} {x + r:.1f},{y:.1f} "
            f"H{x + w - r:.1f} Q{x + w:.1f},{y:.1f} {x + w:.1f},{y + r:.1f} V{y + h:.1f} Z")


def panel(t, theme, x0, y0, w, h, title, keys, values, color, pid, partial_last):
    """One small-multiple: its own title, gridlines, bars, values and months."""
    out = []
    out.append(f'<text x="{x0:.1f}" y="{y0:.1f}" font-family="{MONO}" font-size="13" '
               f'font-weight="600" letter-spacing="1.2" fill="{t["muted"]}">'
               f'<tspan fill="{color}">&#9632;</tspan> {esc(title.upper())}</text>')
    total = sum(values)
    out.append(f'<text x="{x0 + w:.1f}" y="{y0:.1f}" text-anchor="end" font-family="{SANS}" '
               f'font-size="14" fill="{t["faint"]}">{total:,} in all</text>')
    top_pad, bottom_pad = 34, 30
    py0, py1 = y0 + top_pad, y0 + h - bottom_pad
    ph = py1 - py0
    vmax, step = nice_max(max(values) or 1)
    for g in range(0, vmax + 1, step):
        gy = py1 - ph * g / vmax
        stroke = t["border"] if g == 0 else t["grid"]
        out.append(f'<line x1="{x0:.1f}" y1="{gy:.1f}" x2="{x0 + w:.1f}" y2="{gy:.1f}" '
                   f'stroke="{stroke}" stroke-width="1"/>')
    n = len(keys)
    slot = w / n
    bw = min(48.0, slot * 0.56)
    for i, ((y, m), v) in enumerate(zip(keys, values)):
        cx = x0 + slot * (i + 0.5)
        bh = ph * v / vmax
        bx, by = cx - bw / 2, py1 - bh
        partial = partial_last and i == n - 1
        if v > 0:
            d = bar_path(bx, by, bw, bh, 4)
            if partial:
                out.append(f'<path d="{d}" fill="{color}" fill-opacity="0.18" '
                           f'stroke="{color}" stroke-width="1.5" stroke-dasharray="4 3"/>')
                out.append(f'<path d="{d}" fill="url(#hatch-{pid})"/>')
            else:
                out.append(f'<path d="{d}" fill="{color}"/>')
        out.append(f'<text x="{cx:.1f}" y="{by - 8:.1f}" text-anchor="middle" font-family="{SANS}" '
                   f'font-size="17" font-weight="700" fill="{t["fg"]}">{v}</text>')
        label = MONTHS[m - 1] + ("*" if partial else "")
        out.append(f'<text x="{cx:.1f}" y="{py1 + 21:.1f}" text-anchor="middle" font-family="{SANS}" '
                   f'font-size="15" fill="{t["muted"]}">{label}</text>')
    return out


def render(theme, keys, prs, rels, start, today, partial):
    t = THEMES[theme]
    W, H = 800, 340
    o = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" '
         f'viewBox="0 0 {W} {H}" role="img" aria-labelledby="t">']
    months = ", ".join(f"{MONTHS[m - 1]} {p}" for (_, m), p in zip(keys, prs))
    rmonths = ", ".join(f"{MONTHS[m - 1]} {r}" for (_, m), r in zip(keys, rels))
    o.append(f'  <title id="t">Caprock pace per month. Merged pull requests: {months}. '
             f'Releases: {rmonths}.</title>')
    o.append("  <defs>")
    for pid, key in (("prs", "prs"), ("rel", "rel")):
        o.append(f'    <pattern id="hatch-{pid}" width="7" height="7" patternUnits="userSpaceOnUse" '
                 f'patternTransform="rotate(45)"><line x1="0" y1="0" x2="0" y2="7" '
                 f'stroke="{t[key]}" stroke-width="2.5"/></pattern>')
    o.append("  </defs>")
    o.append(f'  <rect x="0.5" y="0.5" width="{W - 1}" height="{H - 1}" rx="18" '
             f'fill="{t["bg"]}" stroke="{t["border"]}"/>')
    o.append(f'  <text x="40" y="50" font-family="{SANS}" font-size="24" font-weight="700" '
             f'letter-spacing="-0.4" fill="{t["fg"]}">Shipped every month since the first commit</text>')
    py, ph = 92, 200
    for line in panel(t, theme, 40, py, 420, ph, "Merged pull requests", keys, prs,
                      t["prs"], "prs", partial):
        o.append("  " + line)
    for line in panel(t, theme, 508, py, 252, ph, "Releases", keys, rels,
                      t["rel"], "rel", partial):
        o.append("  " + line)
    cap = (f"Measured from git tags and merged pull requests, {today.isoformat()}. "
           f"{MONTHS_LONG[start.month - 1]} from the {ordinal(start.day)}")
    if partial:
        cap += f"; * {MONTHS_LONG[today.month - 1]} to the {ordinal(today.day)}"
    cap += "."
    o.append(f'  <text x="40" y="{H - 24}" font-family="{SANS}" font-size="13" '
             f'fill="{t["faint"]}">{esc(cap)}</text>')
    o.append("</svg>")
    return "\n".join(o) + "\n"


def ordinal(n):
    suf = "th" if 10 <= n % 100 <= 20 else {1: "st", 2: "nd", 3: "rd"}.get(n % 10, "th")
    return f"{n}{suf}"


def main(argv):
    today = dt.date.today()
    path = None
    i = 0
    while i < len(argv):
        if argv[i] == "--today":
            today = dt.date.fromisoformat(argv[i + 1])
            i += 2
        else:
            path = argv[i]
            i += 1
    start = first_commit_date()
    keys = month_keys(start, today)
    rels = count(tag_dates(today), keys)
    prs = count(pr_dates(path, today), keys)
    last_day = (dt.date(today.year + today.month // 12, today.month % 12 + 1, 1)
                - dt.timedelta(days=1))
    partial = today < last_day
    for (y, m), p, r in zip(keys, prs, rels):
        print(f"{y}-{m:02d}  merged PRs {p:5d}  releases {r:4d}")
    print(f"total    merged PRs {sum(prs):5d}  releases {sum(rels):4d}  (to {today})")
    os.makedirs(OUT_DIR, exist_ok=True)
    for theme, name in (("dark", "pace.svg"), ("light", "pace-light.svg")):
        with open(os.path.join(OUT_DIR, name), "w", encoding="utf-8") as f:
            f.write(render(theme, keys, prs, rels, start, today, partial))
        print("wrote", os.path.join("docs", "readme", name))


if __name__ == "__main__":
    main(sys.argv[1:])
