#!/usr/bin/env bash
#
# Build the macOS desktop app for a release tag, check it, attach it to that
# tag's GitHub release, and render the Homebrew cask (WP-17).
#
# The daemon release comes first (goreleaser, from release.yml or by hand);
# this adds Caprock_<version>_universal.dmg to it. The app carries a daemon
# built from the same commit with the same version stamp, so it must run on a
# clean checkout of the tag itself.
#
# Release.yml's app-macos-build job runs this same script with --no-upload,
# alongside verify, and its app-macos job attaches the files once goreleaser
# has published the release. Run it by hand when Actions is down:
#
#   git checkout vX.Y.Z
#   make app-release TAG=vX.Y.Z                          # build, check, upload
#   make app-release TAG=vX.Y.Z ARGS=--no-upload         # build and check only
#   make app-release TAG=vX.Y.Z ARGS="--no-upload --cask-pr"
#
# Flags:
#   --no-upload  build, check and render; do not touch the GitHub release
#   --clobber    replace a .dmg already attached to the release
#   --cask-pr    open a pull request on dspv/homebrew-tap with the cask
#   --warm-cache compile the universal app and stop: no tag needed (TAG is any
#                vX.Y.Z), no .dmg, no signing, no checks, nothing uploaded.
#                ci.yml's app-release-cache job runs it on master, so the Rust
#                cache release.yml reads holds both architectures' dependencies
#
# Signing (docs/RELEASING.md § The desktop app): with APPLE_SIGNING_IDENTITY
# set to "Developer ID Application: …" the app and its daemon are Developer ID
# signed; with APPLE_API_KEY, APPLE_API_ISSUER and APPLE_API_KEY_PATH as well,
# `tauri build` notarizes and staples the .app and this script notarizes and
# staples the .dmg, and the cask drops its quarantine step. release.yml sets
# them from the Apple secrets (scripts/macos-developer-id.sh); by hand, put
# the Developer ID in a keychain and export the same variables. Otherwise the
# self-signed identity's SHA-1, or nothing (ad-hoc).
#
# Output: app/src-tauri/target/app-release/ (the .dmg and caprock-app.rb, and
# with the updater key in the environment the signed
# Caprock_<v>_universal.app.tar.gz and its .sig, attached beside the .dmg).
#
# The version-less Caprock-macOS.dmg the site links, latest.json for the
# app's updater, and marking the release Latest, are scripts/app-latest.sh's job, run once every OS's files are on
# the release.
#
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

die() { echo "app-release: $*" >&2; exit 1; }

TAG="${1:-}"
[[ -n "$TAG" ]] || die "usage: scripts/app-release.sh vX.Y.Z [--no-upload] [--clobber] [--cask-pr]"
shift
UPLOAD=1 CLOBBER="" CASK_PR=0 WARM=0
for arg in "$@"; do
  case "$arg" in
    --no-upload) UPLOAD=0 ;;
    --warm-cache) WARM=1 UPLOAD=0 ;;
    --clobber) CLOBBER="--clobber" ;;
    --cask-pr) CASK_PR=1 ;;
    *) die "unknown flag $arg" ;;
  esac
done

[[ "$(uname -s)" == Darwin ]] || die "the macOS app builds on macOS only"
[[ "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || die "$TAG is not vX.Y.Z"
VERSION="${TAG#v}"
# Mail's sign-in client IDs (docs/mail-oauth.md), compiled in when the
# environment has them (release.yml passes the GitHub secrets of the same
# names); unset, the flags are empty and Mail offers app passwords.
MAIL_OAUTH=github.com/dspv/caprock/internal/mail/oauth
MAIL_LDFLAGS="-X $MAIL_OAUTH.GoogleClientID=${CAPROCK_MAIL_GOOGLE_CLIENT_ID:-} -X $MAIL_OAUTH.GoogleClientSecret=${CAPROCK_MAIL_GOOGLE_CLIENT_SECRET:-} -X $MAIL_OAUTH.MicrosoftClientID=${CAPROCK_MAIL_MICROSOFT_CLIENT_ID:-}"

# The same tag: the daemon inside the app is built from this checkout.
if [[ "$WARM" == 0 ]]; then
  TAG_COMMIT="$(git rev-parse -q --verify "$TAG^{commit}")" || die "no tag $TAG here (git fetch --tags)"
  [[ "$(git rev-parse HEAD)" == "$TAG_COMMIT" ]] || die "HEAD is not $TAG: git checkout $TAG first"
  git diff --quiet HEAD -- || die "the checkout has uncommitted changes"
fi

if [[ "$UPLOAD" == 1 ]]; then
  gh release view "$TAG" >/dev/null 2>&1 || die "no GitHub release $TAG yet: publish the daemon release first"
fi

export PATH="$HOME/.cargo/bin:$PATH"
command -v rustup >/dev/null && rustup target add aarch64-apple-darwin x86_64-apple-darwin >/dev/null

OUT="app/src-tauri/target/app-release"
rm -rf "$OUT" && mkdir -p "$OUT" app/src-tauri/binaries

echo "→ daemon $VERSION, universal"
# caprock, caprock-pty-host (the binary the daemon holds terminals in) and
# caprock-hook (the small one every agent step runs).
for bin in caprock caprock-pty-host caprock-hook; do
  for arch in arm64 amd64; do
    CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build -trimpath \
      -ldflags "-s -w -X github.com/dspv/caprock/internal/version.Version=$VERSION $MAIL_LDFLAGS" \
      -o "$OUT/$bin-$arch" "./cmd/$bin"
  done
  # tauri-build checks for each architecture's sidecar while compiling it; the
  # bundler then takes the universal one.
  cp "$OUT/$bin-arm64" "app/src-tauri/binaries/$bin-aarch64-apple-darwin"
  cp "$OUT/$bin-amd64" "app/src-tauri/binaries/$bin-x86_64-apple-darwin"
  lipo -create -output "app/src-tauri/binaries/$bin-universal-apple-darwin" "$OUT/$bin-arm64" "$OUT/$bin-amd64"
done

# The signed updater bundle (F20, ADR-042): Caprock.app.tar.gz and its
# minisign .sig, made when the signing key is in the environment
# (TAURI_SIGNING_PRIVATE_KEY and _PASSWORD; GitHub secrets in release.yml,
# ~/.config/caprock-release/ by hand). Without it the release still ships,
# and the app's Update button says no signed update is published.
UPDATER=()
if [[ "$WARM" == 1 ]]; then
  # Nothing ships from a warm-up: no updater bundle, ad-hoc signing.
  unset TAURI_SIGNING_PRIVATE_KEY TAURI_SIGNING_PRIVATE_KEY_PASSWORD APPLE_CERTIFICATE \
    APPLE_CERTIFICATE_PASSWORD APPLE_SIGNING_IDENTITY APPLE_TEAM_ID APPLE_API_KEY APPLE_API_ISSUER APPLE_API_KEY_PATH
elif [[ -n "${TAURI_SIGNING_PRIVATE_KEY:-}" ]]; then
  UPDATER=(--config src-tauri/tauri.updater.conf.json)
else
  echo "  warning: TAURI_SIGNING_PRIVATE_KEY unset: no signed app update for $TAG"
fi

# An empty variable is not an absent one to the bundler: an empty
# APPLE_CERTIFICATE makes it try to import a certificate of no bytes. Unset
# whatever is empty, so a release without the Apple secrets signs as before.
for v in APPLE_CERTIFICATE APPLE_CERTIFICATE_PASSWORD APPLE_SIGNING_IDENTITY APPLE_TEAM_ID \
  APPLE_API_KEY APPLE_API_ISSUER APPLE_API_KEY_PATH; do
  [[ -n "${!v:-}" ]] || unset "$v"
done
NOTARIZE=0
if [[ "${APPLE_SIGNING_IDENTITY:-}" == "Developer ID Application: "* ]]; then
  if [[ -n "${APPLE_API_KEY:-}" && -n "${APPLE_API_ISSUER:-}" && -f "${APPLE_API_KEY_PATH:-}" ]]; then
    NOTARIZE=1
    echo "  Developer ID signing, notarized"
  else
    echo "  warning: Developer ID signing without the App Store Connect key: NOT notarized"
  fi
fi

# Caprock Terminal.app (ADR-101): the universal holder in its own bundle,
# which tauri.conf.json's bundle.macOS.files puts in Contents/Helpers. The
# bundler does not sign a nested bundle, so it is signed here with the
# identity the app gets, before the app is.
echo "→ Caprock Terminal.app"
bash scripts/terminal-helper.sh app/src-tauri/binaries/caprock-pty-host-universal-apple-darwin app/src-tauri/binaries "$VERSION"

# The one cargo build a release makes, shared with --warm-cache so the cache
# that writes is the one a release needs (same targets, profile and flags).
# The .app only: Tauri's own .dmg lays its window out through Finder and
# skips that when CI=true, so the .dmg is scripts/app-dmg.sh's (below).
# Tauri compiles the two architectures one after the other; its runner,
# scripts/app-universal-cargo.sh, compiles them at the same time with Tauri's
# own arguments and environment (x86_64 in target/x86_64-parallel), and
# Tauri joins and bundles them as before.
echo "→ Caprock.app"
(cd app && { [[ -d node_modules ]] || npm ci; } && npx tauri build \
  --target universal-apple-darwin --bundles app --runner "$REPO_ROOT/scripts/app-universal-cargo.sh" \
  --config "{\"version\":\"$VERSION\"}" ${UPDATER[@]+"${UPDATER[@]}"})
if [[ "$WARM" == 1 ]]; then
  archs="$(lipo -archs app/src-tauri/target/universal-apple-darwin/release/caprock-app)"
  [[ "$archs" == *x86_64* && "$archs" == *arm64* ]] || die "the app binary is $archs, not universal"
  echo "  ok: compiled for aarch64 and x86_64 (warm-up: nothing kept)"
  exit 0
fi

DMG_NAME="Caprock_${VERSION}_universal.dmg"
BUILT_APP="app/src-tauri/target/universal-apple-darwin/release/bundle/macos/Caprock.app"
[[ -d "$BUILT_APP" ]] || die "tauri did not produce $BUILT_APP"
DMG="$OUT/$DMG_NAME"
# The branded window (bundle.macOS.dmg) written by dmgbuild, no Finder, and
# the image signed as Tauri signed its own; before notarization, which
# covers the finished file.
echo "→ $DMG_NAME"
bash scripts/app-dmg.sh build "$BUILT_APP" "$DMG"

# Tauri notarizes and staples the .app inside; the .dmg around it is
# notarized and stapled here, so the first open of a downloaded .dmg is
# checked offline too. Stapling changes the file, so it comes before the
# sha256 the cask pins.
if [[ "$NOTARIZE" == 1 ]]; then
  echo "→ notarizing $DMG_NAME"
  notary=(--key "$APPLE_API_KEY_PATH" --key-id "$APPLE_API_KEY" --issuer "$APPLE_API_ISSUER")
  # notarytool may exit non-zero on a rejection too; the status decides.
  # Apple usually answers in minutes but has held a submission for hours
  # (a new team's first one sat "In Progress" overnight), so the wait is
  # long: NOTARY_TIMEOUT, 3h by default. The .app's wait is Tauri's own
  # `notarytool submit --wait`, which has no limit; release.yml's job
  # timeout bounds both.
  result="$(xcrun notarytool submit "$DMG" "${notary[@]}" --wait --timeout "${NOTARY_TIMEOUT:-3h}" --output-format json)" || true
  status="$(python3 -c 'import json,sys; print(json.load(sys.stdin).get("status", ""))' <<<"$result" 2>/dev/null)" ||
    die "notarytool submit failed: $result"
  if [[ "$status" != Accepted ]]; then
    id="$(python3 -c 'import json,sys; print(json.load(sys.stdin).get("id", ""))' <<<"$result")"
    [[ -n "$id" ]] && xcrun notarytool log "$id" "${notary[@]}" >&2 || true
    die "notarization of $DMG_NAME ended $status"
  fi
  xcrun stapler staple -q "$DMG"
  xcrun stapler validate -q "$DMG" || die "no ticket stapled to $DMG_NAME"
  echo "  ok: $DMG_NAME notarized and stapled"
fi

echo "→ checking $DMG_NAME"
hdiutil verify "$DMG" >/dev/null
MNT="$(mktemp -d)"
hdiutil attach -readonly -nobrowse -noautoopen -mountpoint "$MNT" "$DMG" >/dev/null
trap 'hdiutil detach "$MNT" -quiet || true' EXIT
APP="$MNT/Caprock.app"
[[ -d "$APP" ]] || die "no Caprock.app in the .dmg"
[[ -L "$MNT/Applications" ]] || die "no Applications link in the .dmg"
# The branded window (bundle.macOS.dmg): a .DS_Store with the window's size,
# the background picture (an alias to the volume's .background.tiff, the
# repository's 1x and @2x pictures in one) and both icons' positions; without
# it the window opens as a bare white Finder folder. The check also wants the
# volume's Caprock icon (.VolumeIcon.icns and the custom-icon flag).
bash scripts/app-dmg.sh check "$MNT" || die "the .dmg's window is not laid out"
plist() { /usr/libexec/PlistBuddy -c "Print :$1" "$APP/Contents/Info.plist"; }
[[ "$(plist CFBundleIdentifier)" == dev.caprock.app ]] || die "bundle id is $(plist CFBundleIdentifier)"
[[ "$(plist CFBundleShortVersionString)" == "$VERSION" ]] || die "app version is $(plist CFBundleShortVersionString)"
# Developer ID (notarized and stapled when NOTARIZE), the self-signed
# fallback, or ad-hoc, after APPLE_SIGNING_IDENTITY; signed with one identity,
# macOS keeps the microphone and folder answers across updates.
if [[ "$NOTARIZE" == 1 ]]; then
  bash scripts/check-app-signature.sh "$APP" --notarized
else
  bash scripts/check-app-signature.sh "$APP"
fi
HELPER_EXE="Contents/Helpers/Caprock Terminal.app/Contents/MacOS/caprock-pty-host"
for exe in MacOS/caprock-app MacOS/caprock MacOS/caprock-pty-host MacOS/caprock-hook "${HELPER_EXE#Contents/}"; do
  archs="$(lipo -archs "$APP/Contents/$exe")"
  [[ "$archs" == *x86_64* && "$archs" == *arm64* ]] || die "$exe is $archs, not universal"
done
bash scripts/check-app-mic.sh "$APP" # ADR-045
daemon="$("$APP/Contents/MacOS/caprock" version)"
[[ "$daemon" == "caprock $VERSION "* ]] || die "the bundled daemon says: $daemon"
hdiutil detach "$MNT" -quiet && trap - EXIT

UPD_NAME="Caprock_${VERSION}_universal.app.tar.gz"
UPD=""
if [[ ${#UPDATER[@]} -gt 0 ]]; then
  BUNDLE_DIR="app/src-tauri/target/universal-apple-darwin/release/bundle/macos"
  [[ -f "$BUNDLE_DIR/Caprock.app.tar.gz" && -s "$BUNDLE_DIR/Caprock.app.tar.gz.sig" ]] ||
    die "no signed updater bundle in $BUNDLE_DIR"
  cp "$BUNDLE_DIR/Caprock.app.tar.gz" "$OUT/$UPD_NAME"
  cp "$BUNDLE_DIR/Caprock.app.tar.gz.sig" "$OUT/$UPD_NAME.sig"
  UPD="$OUT/$UPD_NAME"
  # The signature records the version it was signed for; the app refuses
  # one that does not match (requireSignedVersion).
  base64 -d <"$UPD.sig" 2>/dev/null | grep -q "version:$VERSION\$" ||
    die "$UPD_NAME.sig does not name $VERSION"
  tar -tzf "$UPD" | grep -q '^Caprock.app/Contents/MacOS/caprock$' ||
    die "$UPD_NAME does not carry the daemon"
  tar -tzf "$UPD" | grep -qxF "Caprock.app/$HELPER_EXE" ||
    die "$UPD_NAME does not carry Caprock Terminal.app"
  # The update is the same notarized .app: its ticket must travel with it.
  if [[ "$NOTARIZE" == 1 ]]; then
    UNPACK="$(mktemp -d)"
    tar -xzf "$UPD" -C "$UNPACK"
    xcrun stapler validate -q "$UNPACK/Caprock.app" || die "$UPD_NAME carries an app without a stapled ticket"
    rm -rf "$UNPACK"
  fi
  echo "  ok: signed updater bundle $UPD_NAME"
fi

SHA="$(shasum -a 256 "$DMG" | cut -d' ' -f1)"
# The template holds a `notarized` and an `unnotarized` variant of the parts
# that differ (the quarantine step and the caveats); keep one, drop the other.
if [[ "$NOTARIZE" == 1 ]]; then keep=notarized drop=unnotarized; else keep=unnotarized drop=notarized; fi
sed -e "s/@VERSION@/$VERSION/" -e "s/@SHA256@/$SHA/" \
  -e "/^ *# >>> $drop\$/,/^ *# <<< $drop\$/d" -e "/^ *# [<>][<>][<>] $keep\$/d" \
  app/packaging/caprock-app.rb.tmpl > "$OUT/caprock-app.rb"
! grep -qE '@[A-Z0-9]+@|# (>>>|<<<) ' "$OUT/caprock-app.rb" || die "the cask has an unrendered placeholder or marker"
if [[ "$NOTARIZE" == 1 ]]; then
  ! grep -q quarantine "$OUT/caprock-app.rb" || die "a notarized cask still clears the quarantine flag"
else
  grep -q com.apple.quarantine "$OUT/caprock-app.rb" || die "the cask lost its quarantine step"
fi
echo "  ok: universal, dev.caprock.app $VERSION, bundles $daemon, signed ${APPLE_SIGNING_IDENTITY:-ad-hoc}"
echo "  $(du -h "$DMG" | cut -f1)  sha256 $SHA"

if [[ "$UPLOAD" == 1 ]]; then
  echo "→ attaching to the $TAG release"
  gh release upload "$TAG" "$DMG" ${UPD:+"$UPD" "$UPD.sig"} $CLOBBER
fi

if [[ "$CASK_PR" == 1 ]]; then
  echo "→ cask pull request on dspv/homebrew-tap"
  TAP="$(mktemp -d)"
  gh repo clone dspv/homebrew-tap "$TAP" -- --depth 1 -q
  mkdir -p "$TAP/Casks" && cp "$OUT/caprock-app.rb" "$TAP/Casks/caprock-app.rb"
  git -C "$TAP" checkout -q -b "caprock-app-$VERSION"
  git -C "$TAP" add Casks/caprock-app.rb
  git -C "$TAP" commit -q -m "caprock-app $VERSION"
  git -C "$TAP" push -q -u origin "caprock-app-$VERSION"
  # --repo and --head: in a fresh clone gh cannot infer the pushed branch.
  (cd "$TAP" && gh pr create --repo dspv/homebrew-tap --head "caprock-app-$VERSION" --title "caprock-app $VERSION" \
    --body "The desktop app's cask for $TAG, rendered by scripts/app-release.sh in dspv/caprock.")
fi

echo ""
echo "Cask: $OUT/caprock-app.rb"
if [[ "$UPLOAD" == 1 && -z "${GITHUB_ACTIONS:-}" ]]; then
  # In CI, release.yml's app-latest job does this once every OS is attached.
  echo "Next, once the Windows and Linux files are attached (or without them):"
  echo "  make app-latest TAG=$TAG            # version-less copies, checksums, mark Latest"
  echo "  make app-latest TAG=$TAG ARGS=--allow-missing"
fi
