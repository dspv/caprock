#!/usr/bin/env python3
"""
check-no-lookbehind.py — fail if a built UI bundle holds a regex lookbehind.

Safari and every iPhone web view before iOS 16.4 cannot parse `(?<=` or
`(?<!`: a regex literal with one is a syntax error when its chunk loads, so
the whole chunk fails, and Caprock for iPhone installs on iOS 15. The UI's
own sources are kept free of it by ui/src/noLookbehind.test.ts; this checks
what was built, where a dependency could bring one in.

Usage:
  python3 scripts/check-no-lookbehind.py <built dir>...   # exit 1 and list each hit

`make e2e-prebuild` (CI's e2e build job) runs it on the dashboard and the
phone's page; the iOS release workflow on the page it ships.
"""

import os
import re
import sys

LOOKBEHIND = re.compile(r"\(\?<[=!]")


def hits(root: str) -> list[str]:
    out = []
    for folder, _, names in os.walk(root):
        for name in sorted(names):
            if not name.endswith((".js", ".mjs")):
                continue
            path = os.path.join(folder, name)
            with open(path, encoding="utf-8", errors="replace") as f:
                text = f.read()
            for m in LOOKBEHIND.finditer(text):
                around = text[max(0, m.start() - 40) : m.start() + 40].replace("\n", " ")
                out.append(f"{path}: …{around}…")
    return out


def main(argv: list[str]) -> int:
    if not argv:
        print(__doc__.strip().split("\n\n")[2], file=sys.stderr)
        return 2
    found = []
    for root in argv:
        if not os.path.isdir(root):
            print(f"check-no-lookbehind: {root} is not a directory", file=sys.stderr)
            return 2
        found += hits(root)
    if found:
        print("Regex lookbehind in the built UI; iOS before 16.4 cannot parse it and the chunk fails to load there:")
        for h in found:
            print(f"  {h}")
        print("Rewrite it without lookbehind (ui/src/lib/notAfter.ts), or find the dependency that brought it.")
        return 1
    print(f"no regex lookbehind in {', '.join(argv)}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
