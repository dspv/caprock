#!/usr/bin/env bash
#
# The cargo of the universal macOS app build: scripts/app-release.sh gives it
# to `tauri build --target universal-apple-darwin` as --runner, so the app
# crate compiles for both architectures at the same time instead of one after
# the other (each is mostly one long single-threaded LTO pass and link).
#
# Tauri (tauri-cli 2.12, interface/rust/desktop.rs) builds a universal app by
# calling its runner twice, in turn, with the same arguments but the target:
#
#   <runner> build --bins --features tauri/custom-protocol --release --target aarch64-apple-darwin
#   <runner> build --bins --features tauri/custom-protocol --release --target x86_64-apple-darwin
#
# then joins target/<triple>/release/caprock-app with lipo and bundles. The
# first call here runs both builds at once, with Tauri's arguments (the target
# swapped) and the environment Tauri gives either call (TAURI_CONFIG, the
# plugins' configuration, MACOSX_DEPLOYMENT_TARGET); the second call, from
# the same Tauri process with the same arguments, takes what the first built
# instead of asking cargo again. Cargo would not find it fresh: the app
# crate's OUT_DIR starts empty on CI (the Rust cache keeps dependencies only),
# and tauri-codegen writes its assets there while the crate compiles, newer
# than the build cargo recorded, so a second cargo call compiles it again.
# Any other call is plain cargo.
#
# Two cargo processes in one target directory take turns (each holds its build
# and artifact directory locks to the end), so x86_64 builds in a target
# directory of its own, target/x86_64-parallel, and its executables are copied
# to target/x86_64-apple-darwin/<profile>, where lipo reads them. Profile,
# features and flags are Tauri's: only where x86_64's intermediate files live
# differs.
#
# aarch64's output streams as usual; x86_64's goes to a file printed when it
# ends. Either failing fails the call, after both outputs are shown.
#
set -uo pipefail

die() { echo "app-universal-cargo: $*" >&2; exit 1; }

target="" profile=debug prev=""
x86_args=()
for arg in "$@"; do
  case "$prev" in
    --target) target="$arg" arg=x86_64-apple-darwin ;;
    --profile) profile="$arg" ;;
  esac
  [[ "$arg" == --release ]] && profile=release
  x86_args+=("$arg")
  prev="$arg"
done
[[ "$profile" == dev ]] && profile=debug

base="${CARGO_TARGET_DIR:-$PWD/target}"
x86_dir="$base/x86_64-parallel"
# What the first call built x86_64 for: Tauri's process and the arguments.
stamp="$x86_dir/built-alongside"
want="$PPID $(printf '%q ' "${x86_args[@]}")"

copy_x86() {
  mkdir -p "$base/x86_64-apple-darwin/$profile"
  find "$x86_dir/x86_64-apple-darwin/$profile" -maxdepth 1 -type f -perm -0100 \
    -exec cp -p {} "$base/x86_64-apple-darwin/$profile/" \; || die "could not copy the x86_64 executables"
}

case "$target" in
  aarch64-apple-darwin)
    rm -f "$stamp"
    log="$(mktemp -t caprock-cargo-x86_64)" || die "no temporary file"
    echo "app-universal-cargo: x86_64-apple-darwin builds alongside (in $x86_dir); its output follows"
    CARGO_TARGET_DIR="$x86_dir" cargo "${x86_args[@]}" >"$log" 2>&1 &
    pid=$!
    trap 'kill "$pid" 2>/dev/null' EXIT
    cargo "$@"
    arm=$?
    wait "$pid"
    x86=$?
    trap - EXIT
    echo "app-universal-cargo: x86_64-apple-darwin's output:"
    cat "$log"
    rm -f "$log"
    [[ "$arm" == 0 ]] || die "the aarch64-apple-darwin build failed (exit $arm)"
    [[ "$x86" == 0 ]] || die "the x86_64-apple-darwin build failed (exit $x86)"
    copy_x86
    echo "$want" >"$stamp"
    ;;
  x86_64-apple-darwin)
    if [[ -f "$stamp" && "$(cat "$stamp")" == "$want" ]]; then
      rm -f "$stamp"
      echo "app-universal-cargo: x86_64-apple-darwin was built alongside aarch64-apple-darwin, with these arguments"
    else
      rm -f "$stamp"
      CARGO_TARGET_DIR="$x86_dir" cargo "$@" || die "the x86_64-apple-darwin build failed"
      copy_x86
    fi
    ;;
  *)
    exec cargo "$@"
    ;;
esac
