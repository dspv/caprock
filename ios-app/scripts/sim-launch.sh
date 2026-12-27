#!/usr/bin/env bash
# sim-launch.sh <App.app> <out-dir>: installs a simulator build on the newest
# iPhone simulator, opens it, and fails when it is not running 20 s later.
# Leaves a screenshot, and the app's crash reports if there are any, in out-dir.
set -euo pipefail
app=$1 out=$2
mkdir -p "$out"
id=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$app/Info.plist")
sdk=$(xcrun --sdk iphonesimulator --show-sdk-version)
# An iPhone on the SDK's own iOS: what is asked is whether the app opens there.
udid=$(xcrun simctl list devices available --json | python3 -c '
import json, sys
want = "iOS-" + sys.argv[1].replace(".", "-")
for runtime, devices in json.load(sys.stdin)["devices"].items():
    for d in devices:
        if runtime.endswith(want) and d["name"].startswith("iPhone"):
            print(d["udid"]); sys.exit()
' "$sdk")
[ -n "$udid" ] || { echo "no iPhone simulator with iOS $sdk"; xcrun simctl list devices available; exit 1; }
echo "iOS $sdk, simulator $udid, $id"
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
