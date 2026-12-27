"""Tests for scripts/pricing-propose.py, offline, against local git repositories.

    python3 -m unittest discover -s scripts -p 'test_*.py'   (make test-scripts)
"""

import importlib.util
import io
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from unittest import mock

HERE = pathlib.Path(__file__).resolve().parent

_spec = importlib.util.spec_from_file_location("pricing_propose", HERE / "pricing-propose.py")
pp = importlib.util.module_from_spec(_spec)
sys.modules["pricing_propose"] = pp
_spec.loader.exec_module(pp)

URL = "https://vendor.example/pricing"
DAY = "2030-03-10"


def prices(inp, cw5, cw1, cr, out):
    return {"input": inp, "cache_write_5m": cw5, "cache_write_1h": cw1, "cache_read": cr, "output": out}


def row(mid, *p, display=None, **more):
    return {"id": mid, "display": display or mid, **prices(*p), "context_window": 1000000, **more}


def item(mid, *p, source="anthropic", display=None, owned=True, **more):
    return {"source": source, "model": mid, "display": display or mid, "page": prices(*p), "url": URL,
            "owned": owned, "tier_text": [], "tier_prices": {}, "context_window": 1000000, **more}


def found(day=DAY, **kinds):
    f = {k: [] for k in ("missing", "changed", "collision", "dated", "context")}
    return {"checked": day, "findings": {**f, **kinds}}


def table():
    return {"schema": 1, "version": "2030-03-01.2", "fetched_at": "2030-03-01", "notes": ["old note"],
            "corrections": [], "models": [
                row("claude-opus-5-6", 4.0, 5.0, 8.0, 0.2, 20.0, display="Claude Opus 5.6"),
                row("claude-sonnet-5-6", 2.0, 2.5, 4.0, 0.1, 10.0, display="Claude Sonnet 5.6"),
                row("minimax-m4", 0.8, 0.8, 0.8, 0.05, 3.1, display="MiniMax M4"),
                row("gpt-6-sol", 2.0, 2.5, 2.5, 0.2, 10.0, display="GPT-6 Sol", tiers=[
                    {"above_prompt_tokens": 272000, **prices(4.0, 5.0, 5.0, 0.4, 15.0)}])]}


def rows(t, mid):
    return [r for r in t["models"] if r["id"] == mid]


PICKER = """export const MODELS: [value: string, label: string][] = [
  ['claude-opus-5-6', 'Opus 5.6 · all-rounder'],
  ['claude-sonnet-5-6', 'Sonnet 5.6 · fast, cheap'],
]
"""


class NewModelTest(unittest.TestCase):
    def test_gets_a_row_a_note_and_a_version(self):
        new, added, changed, by_hand = pp.propose(table(), found(missing=[
            item("claude-opus-5-7", 5.0, 6.25, 10.0, 0.25, 25.0, display="Claude Opus 5.7")]))
        self.assertEqual(new["models"][0], row("claude-opus-5-7", 5.0, 6.25, 10.0, 0.25, 25.0, display="Claude Opus 5.7"))
        self.assertEqual((new["version"], new["fetched_at"]), (DAY + ".1", DAY))
        for part in (DAY, URL, "$5/$6.25/$10/$0.25/$25"):
            self.assertIn(part, new["notes"][0])
        self.assertEqual(new["corrections"], [])  # it was unpriced, not mispriced
        self.assertEqual((len(added), changed, by_hand), (1, [], []))

    def test_second_change_of_a_day_counts_up(self):
        new, *_ = pp.propose(table(), found("2030-03-01", missing=[item("claude-opus-5-7", 5.0, 6.25, 10.0, 0.25, 25.0)]))
        self.assertEqual(new["version"], "2030-03-01.3")

    def test_unlisted_cache_write_follows_the_vendor(self):
        new, *_ = pp.propose(table(), found(missing=[
            item("minimax-m5", 1.0, None, None, 0.1, 4.0, source="minimax", display="MiniMax-M5"),
            item("gemini-9-argon", 1.0, None, None, 0.1, 4.0, source="google", display="Gemini 9 Argon")]))
        self.assertEqual(rows(new, "minimax-m5")[0]["cache_write_1h"], 1.0)
        self.assertEqual(rows(new, "gemini-9-argon")[0]["cache_write_1h"], 0.0)

    def test_long_prompt_tier_stated_or_taken_from_the_vendor(self):
        t = prices(4.0, 5.0, 5.0, 0.2, 15.0)
        new, added, *_ = pp.propose(table(), found(missing=[
            item("gpt-7-sol", 2.0, 2.5, 2.5, 0.1, 10.0, source="openai", tier_text=["long context: input $4"], tier_prices=t),
            item("claude-haiku-6", 2.0, 2.5, 2.5, 0.1, 10.0, tier_text=["for prompts over 100,000 tokens: in $4"], tier_prices=t),
            item("gemini-9-pro", 2.0, 2.5, 2.5, 0.1, 10.0, source="google", tier_text=["input: $4.00, prompts > 200k tokens"], tier_prices=t)]))
        self.assertEqual([rows(new, m)[0]["tiers"][0]["above_prompt_tokens"] for m in
                          ("gpt-7-sol", "claude-haiku-6", "gemini-9-pro")], [272000, 100000, 200000])
        self.assertEqual([bool(a["unsure"]) for a in added], [True, False, False])

    def test_tier_with_no_known_threshold_is_left(self):
        _, added, _, by_hand = pp.propose(table(), found(missing=[
            item("claude-haiku-6", 2.0, 2.5, 2.5, 0.1, 10.0, tier_text=["big prompts"], tier_prices=prices(4.0, 5.0, 5.0, 0.2, 15.0))]))
        self.assertEqual((added, len(by_hand)), ([], 1))

    def test_only_the_vendors_own_page_is_believed(self):
        # Codex's catalog lists a model without a price; OpenAI's page prices it.
        catalog = item("gpt-7-sol", None, None, None, None, None, source="codex", owned=False)
        priced = item("gpt-7-sol", 2.0, 2.5, 2.5, 0.1, 10.0, source="openai")
        _, added, _, by_hand = pp.propose(table(), found(missing=[catalog, priced]))
        self.assertEqual((len(added), by_hand), (1, []))
        _, added, _, by_hand = pp.propose(table(), found(missing=[catalog]))
        self.assertEqual((added, len(by_hand)), ([], 1))

    def test_doubtful_figures_are_left(self):
        for p in ((None, None, None, 0.1, 10.0), (2.0, 2.5, 4.0, None, 10.0), (0.0, 0.0, 0.0, 0.0, 0.0),
                  (10.0, 12.5, 20.0, 1.0, 2.0), (2.0, 2.5, 4.0, 5.0, 10.0), (2.0, 0.1, 4.0, 0.1, 10.0),
                  (2.0, 2.5, 4.0, 0.1, 5000.0)):
            new, added, _, by_hand = pp.propose(table(), found(missing=[item("claude-opus-5-7", *p)]))
            self.assertEqual((added, len(by_hand)), ([], 1), p)
            self.assertEqual(new, table())

    def test_an_id_that_is_not_one_never_reaches_a_file(self):
        bad = "claude-opus-5-7'], ['x"
        new, added, _, by_hand = pp.propose(table(), found(missing=[item(bad, 5.0, 6.25, 10.0, 0.25, 25.0)]))
        self.assertEqual((new, added), (table(), []))
        self.assertNotIn("'", by_hand[0]["model"])

    def test_names_as_the_table_writes_them(self):
        for mid, display, want in (("gpt-6.3-astra", "gpt-6.3-astra", "GPT-6.3 Astra"), ("gpt-7-mini", "gpt-7-mini", "GPT-7 mini"),
                                   ("gpt-7-codex", "gpt-7-codex", "GPT-7-Codex"), ("kimi-k3.2-flash", "kimi-k3.2-flash", "Kimi K3.2 Flash"),
                                   ("minimax-m4-highspeed", "MiniMax-M4-Highspeed", "MiniMax M4 Highspeed"),
                                   ("claude-opus-5-7", "Claude Opus 5.7", "Claude Opus 5.7")):
            self.assertEqual(pp.title(mid, display), want)


class ChangedPriceTest(unittest.TestCase):
    change = staticmethod(lambda: item("minimax-m4", 1.0, None, None, 0.1, 4.0, source="minimax"))

    def test_old_price_keeps_its_days(self):
        new, _, changed, _ = pp.propose(table(), found(changed=[self.change()]))
        old, now = rows(new, "minimax-m4")
        self.assertEqual((old["until"], old["input"], old["output"]), ("2030-03-09", 0.8, 3.1))
        self.assertNotIn("until", now)
        self.assertEqual([now[k] for k in pp.FIELDS], [1.0, 1.0, 1.0, 0.1, 4.0])  # writes still equal input
        self.assertEqual((new["corrections"][0]["model"], new["corrections"][0]["from"]), ("minimax-m4", DAY))
        self.assertEqual(changed[0]["since"], DAY)

    def test_waiting_for_a_merge_does_not_move_the_day(self):
        first, *_ = pp.propose(table(), found(changed=[self.change()]))
        later, _, changed, _ = pp.propose(table(), found("2030-03-14", changed=[self.change()]), previous=first)
        self.assertEqual((rows(later, "minimax-m4")[0]["until"], changed[0]["since"]), ("2030-03-09", DAY))
        # Another price since is another day.
        other = item("minimax-m4", 1.2, None, None, 0.1, 4.0, source="minimax")
        _, _, changed, _ = pp.propose(table(), found("2030-03-14", changed=[other]), previous=first)
        self.assertEqual(changed[0]["since"], "2030-03-14")

    def test_tier_moves_with_it(self):
        c = item("gpt-6-sol", 3.0, 3.75, 3.75, 0.3, 12.0, source="openai", tier_prices=prices(6.0, 7.5, 7.5, 0.6, 18.0))
        new, *_ = pp.propose(table(), found(changed=[c]))
        old, now = rows(new, "gpt-6-sol")
        self.assertEqual((old["tiers"][0]["input"], now["tiers"][0]["input"], now["tiers"][0]["above_prompt_tokens"]), (4.0, 6.0, 272000))

    def test_left_to_a_person(self):
        dated = table()
        dated["models"][2]["until"] = "2030-12-31"
        dated["models"].insert(3, row("minimax-m4", 2.0, 2.0, 2.0, 0.1, 6.0, until="2031-12-31"))
        for t, c in ((table(), {**self.change(), "owned": False}),  # another vendor's page
                     (table(), item("minimax-m4", 0.8, None, None, 0.05, 31.0, source="minimax")),  # ten times
                     (table(), item("gpt-6-sol", 3.0, 3.75, 3.75, 0.3, 12.0, source="openai")),  # its tier not read
                     (dated, self.change())):
            new, _, changed, by_hand = pp.propose(t, found(changed=[c]))
            self.assertEqual((new, changed, len(by_hand)), (t, [], 1))

    def test_other_findings_are_listed_in_plain_words(self):
        d = item("claude-opus-5-6", 4.0, 5.0, 8.0, 0.2, 20.0, announced=["now $4, @someone <b>$9</b> from May 1, 2030"])
        _, _, _, by_hand = pp.propose(table(), found(
            dated=[d], context=[{"model": "claude-opus-5-6", "table": 1000000, "page": 2000000}]))
        self.assertEqual(len(by_hand), 2)
        self.assertNotRegex(by_hand[0]["why"], "[@<>]")
        self.assertIn("2,000,000", by_hand[1]["why"])


class PickerTest(unittest.TestCase):
    def moved(self, *ids):
        return pp.picker(PICKER, [{"row": {"id": i}} for i in ids])

    def test_family_line_moves_to_the_newest(self):
        text, offered = self.moved("claude-opus-5-7", "claude-opus-6", "gpt-7-sol", "claude-mythos-6")
        self.assertIn("  ['claude-opus-6', 'Opus 6 · all-rounder'],\n", text)
        self.assertIn("'claude-sonnet-5-6'", text)
        self.assertEqual(offered, ["claude-opus-6"])

    def test_older_model_changes_nothing(self):
        self.assertEqual(self.moved("claude-opus-5-1"), (PICKER, []))

    def test_the_real_picker_has_the_shape_it_edits(self):
        text = (pp.ROOT / "ui/src/lib/claudeModels.ts").read_text(encoding="utf-8")
        for fam in ("fable", "opus", "sonnet", "haiku"):
            out, offered = pp.picker(text, [{"row": {"id": f"claude-{fam}-99"}}])
            self.assertEqual(offered, [f"claude-{fam}-99"])
            self.assertIn(f"  ['claude-{fam}-99', '{fam.capitalize()} 99 · ", out)


class TextTest(unittest.TestCase):
    def test_no_other_line_of_the_table_changes(self):
        raw = (pp.ROOT / "pricing/pricing.json").read_text(encoding="utf-8")
        self.assertEqual(pp.written(json.loads(raw), raw), raw)

    def test_fragment_and_message(self):
        _, added, changed, by_hand = pp.propose(table(), found(
            missing=[item("claude-opus-5-7", 5.0, 6.25, 10.0, 0.25, 25.0, display="Claude Opus 5.7")],
            changed=[ChangedPriceTest.change()]))
        frag = pp.fragment(added, changed, ["claude-opus-5-7"])
        self.assertTrue(frag.startswith("---\nkind: Fixed\n---\n- **pricing:** Claude Opus 5.7 has its price ($5 input"))
        self.assertIn("since 2030-03-10", " ".join(frag.split()))
        self.assertLessEqual(max(map(len, frag.splitlines())), 78)
        msg = pp.message(added, changed, by_hand, ["claude-opus-5-7"], "abc")
        self.assertLessEqual(len(msg.splitlines()[0]), 72)
        for part in (URL, "claude --model claude-opus-5-7 -p hi", "REAL_CLAUDE_MODELS", "Pricing-Proposal: abc"):
            self.assertIn(part, msg)


class PushTest(unittest.TestCase):
    """The branch, against a bare repository and a gh that answers from a list."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = pathlib.Path(tmp.name)
        self.origin, self.work = self.tmp / "origin.git", self.tmp / "work"
        env = {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "A", "GIT_AUTHOR_EMAIL": "a@example.com",
               "GIT_COMMITTER_NAME": "A", "GIT_COMMITTER_EMAIL": "a@example.com"}
        p = mock.patch.dict(os.environ, env)
        p.start()
        self.addCleanup(p.stop)
        self.git(self.tmp, "init", "-q", "--bare", "-b", "master", str(self.origin))
        self.git(self.tmp, "init", "-q", "-b", "master", str(self.work))
        for path, text in (("pricing/pricing.json", json.dumps(table(), indent=2) + "\n"),
                           ("ui/src/lib/claudeModels.ts", PICKER), ("changes/unreleased/other.md", "x\n")):
            (self.work / path).parent.mkdir(parents=True, exist_ok=True)
            (self.work / path).write_text(text, encoding="utf-8")
        self.git(self.work, "add", ".")
        self.git(self.work, "commit", "-q", "-m", "start")
        self.git(self.work, "remote", "add", "origin", str(self.origin))
        self.git(self.work, "push", "-q", "origin", "master")
        self.prs = []
        real = pp.run

        def run(root, *cmd):
            return json.dumps(self.prs) if cmd[0] == "gh" else real(root, *cmd)
        p = mock.patch.object(pp, "run", run)
        p.start()
        self.addCleanup(p.stop)

    def git(self, cwd, *a):
        # The bot's identity comes from -c, which these variables would beat.
        return subprocess.run(["git", *a], cwd=cwd, check=True, capture_output=True, text=True).stdout.strip()

    def tip(self):
        return self.git(self.origin, "rev-parse", pp.BRANCH)

    def push(self, doc):
        """One day's run: a fresh checkout of master, then the script."""
        self.git(self.work, "checkout", "-q", "-f", "master")
        f = self.tmp / "findings.json"
        f.write_text(json.dumps(doc), encoding="utf-8")
        out = io.StringIO()
        keep = {k: os.environ.pop(k) for k in list(os.environ) if k.startswith(("GIT_AUTHOR", "GIT_COMMITTER"))}
        try:
            with redirect_stdout(out):
                self.assertEqual(pp.main([str(f), "--push", "--root", str(self.work)]), 0)
        finally:
            os.environ.update(keep)
        return out.getvalue()

    opus = staticmethod(lambda: item("claude-opus-5-7", 5.0, 6.25, 10.0, 0.25, 25.0, display="Claude Opus 5.7"))

    def test_one_commit_on_master_with_the_whole_change(self):
        out = self.push(found(missing=[self.opus()]))
        self.assertIn("compare/master...pricing/proposal", out)
        self.assertEqual(self.git(self.origin, "log", "--format=%ae", f"master..{pp.BRANCH}"), pp.BOT_EMAIL)
        self.assertEqual(self.git(self.origin, "diff", "--name-only", "master", pp.BRANCH).split(),
                         ["changes/unreleased/pricing-2030-03-10-1.md", "pricing/pricing.json", "ui/src/lib/claudeModels.ts"])

    def test_same_findings_push_nothing_and_new_ones_replace(self):
        self.push(found(missing=[self.opus()]))
        first = self.tip()
        self.assertIn("A change is ready", self.push(found("2030-03-11", missing=[self.opus()])))
        self.assertEqual(self.tip(), first)
        self.push(found("2030-03-12", missing=[self.opus()], changed=[ChangedPriceTest.change()]))
        self.assertNotEqual(self.tip(), first)
        self.assertEqual(self.git(self.origin, "rev-list", "--count", f"master..{pp.BRANCH}"), "1")

    def test_an_open_pull_request_is_left_alone(self):
        self.push(found(missing=[self.opus()]))
        first = self.tip()
        self.prs = [{"number": 7, "state": "OPEN", "headRefOid": first}]
        self.assertIn("#7 is open", self.push(found(changed=[ChangedPriceTest.change()])))
        self.assertEqual(self.tip(), first)

    def test_a_persons_commit_is_left_until_its_pull_request_is_done(self):
        self.push(found(missing=[self.opus()]))
        self.git(self.work, "commit", "-q", "--allow-empty", "-m", "by hand")
        self.git(self.work, "push", "-q", "origin", f"HEAD:refs/heads/{pp.BRANCH}")
        mine = self.tip()
        self.assertIn("a person's commits", self.push(found(changed=[ChangedPriceTest.change()])))
        self.assertEqual(self.tip(), mine)
        self.prs = [{"number": 7, "state": "MERGED", "headRefOid": mine}]
        self.push(found(changed=[ChangedPriceTest.change()]))
        self.assertNotEqual(self.tip(), mine)

    def test_nothing_to_propose_makes_no_branch(self):
        out = self.push(found(context=[{"model": "claude-opus-5-6", "table": 1000000, "page": 2000000}]))
        self.assertIn("No change is proposed", out)
        self.assertEqual(self.git(self.origin, "branch", "--list", pp.BRANCH), "")


if __name__ == "__main__":
    unittest.main()
