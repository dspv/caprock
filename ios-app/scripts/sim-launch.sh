#!/usr/bin/env bash
# sim-launch.sh <App.app> <out-dir>: installs a simulator build on the newest
# iPhone simulator, opens it, and fails when it is not running 20 s later.
# Leaves a screenshot, and the app's crash reports if there are any, in out-dir.
set -euo pipefail
app=$1 out=$2
mkdir -p "$out"
id=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$app/Info.plist")
sdk=$(xcrun --sdk iphonesimulator --show-sdk-version)
# An iPhone on the newest iOS of the SDK's major version: a runner can have a
# newer SDK than simulators (27.3 and 27.2 on 2026-12-27).
udid=$(xcrun simctl list devices available --json | python3 -c '
import json, re, sys
major, best = int(sys.argv[1].split(".")[0]), None
for runtime, devices in json.load(sys.stdin)["devices"].items():
    m = re.search(r"\.iOS-(\d+)-(\d+)", runtime)
    if not m or int(m[1]) != major:
        continue
    for d in devices:
        if d["name"].startswith("iPhone ") and (best is None or int(m[2]) > best[0]):
            best = (int(m[2]), d["udid"], d["name"])
if best:
    print(best[1])
    print(f"{best[2]}, iOS {major}.{best[0]}", file=sys.stderr)
' "$sdk")
[ -n "$udid" ] || { echo "no iPhone simulator with iOS ${sdk%%.*}"; xcrun simctl list devices available; exit 1; }
echo "SDK $sdk, simulator $udid, $id"
xcrun simctl bootstatus "$udid" -b
xcrun simctl install "$udid" "$app"
xcrun simctl launch "$udid" "$id"
sleep 20
xcrun simctl io "$udid" screenshot "$out/open.png" || true
if ! xcrun simctl spawn "$udid" launchctl list | grep -F "$id"; then
  echo "$id is not running 20 s after it was opened"
  find ~/Library/Logs/DiagnosticReports -name 'App*' -newer "$app/Info.plist" -exec cp {} "$out/" \; 2>/dev/null || true
  exit 1
fi
