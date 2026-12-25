#!/bin/sh
# Only install Caprock, change nothing else (ADR-133), made by Caprock on the
# computer you work on, for a Linux machine you already use. It runs over ssh
# as the user you log in as, never as root, and for that user alone:
#   - puts caprock, caprock-hook and caprock-pty-host 0.201.0 into
#     ~/.local/bin, the archive checked by
#     its SHA-256, and its minisign signature where this machine has minisign
#   - adds Caprock's hooks to ~/.claude/settings.json (a copy is kept)
#   - starts Caprock in the background, and asks the system to keep it running
#     after you log out; it asks for no password
#   - links it to the computer you work on with the key below, which turns on
#     access from anywhere here for that computer
# It stops, with nothing installed, when other people can log in here, unless
# you said you trust them: Caprock takes anyone on this machine for its owner.
#
# The key works once, for 60 minutes from when it was made, and carries no
# token or credential.

# The values this script was made with.
CAPROCK_VERSION='0.201.0'
CAPROCK_DOWNLOAD='https://github.com/dspv/caprock/releases/download/v0.201.0'
CAPROCK_SHA256_AMD64='a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1'
CAPROCK_SHA256_ARM64='b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2'
CAPROCK_MINISIGN_KEY='RWTX1RX33pVjQu6PgjfJjd9yG0IAEMskOZbDzsOMugDUiz5sTShBZ1rB'
CAPROCK_TRUST_OTHERS=0
CAPROCK_JOIN_KEY='cj1-AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyAhIiMkJSYnKCkqKywtLi8wMTIzNDU2Nzg5Ojs8PT4_QEFCQ0RFRkdISUpLTE1OT1A'

# Read whole before it runs; no step reads standard input.
{
set -eu
umask 022

STEP='start'
work=''
on_exit() {
	rc=$?
	if [ -n "$work" ]; then
		rm -rf "$work"
	fi
	if [ "$rc" -ne 0 ]; then
		echo "caprock setup: stopped at step \"$STEP\" (exit $rc)" >&2
	fi
}
trap on_exit EXIT
trap 'exit 130' INT TERM HUP

step() {
	STEP=$1
	echo
	echo "==> caprock setup: $1"
}

stop() {
	echo "caprock setup: $*" >&2
	exit 1
}

step 'check the system'
[ "$(uname -s)" = Linux ] || stop "this is $(uname -s): only a Linux machine can be set up this way. Nothing was installed"
uid=$(id -u)
me=$(id -un)
[ "$uid" -ne 0 ] || stop 'this logs in as root, and agents should not run as root: log in as the user they are to run as. For a new server choose the full setup instead. Nothing was installed'
[ -n "${HOME:-}" ] && [ -w "$HOME" ] || stop "$me has no home folder to install into. Nothing was installed"
case "$(uname -m)" in
x86_64 | amd64)
	arch=amd64
	sha=$CAPROCK_SHA256_AMD64
	;;
aarch64 | arm64)
	arch=arm64
	sha=$CAPROCK_SHA256_ARM64
	;;
*) stop "this processor ($(uname -m)) is not supported: Caprock ships amd64 and arm64 for Linux. Nothing was installed" ;;
esac
for c in tar gzip sha256sum awk; do
	command -v "$c" >/dev/null 2>&1 || stop "$c is missing here: have it installed, then try again. Nothing was installed"
done
command -v curl >/dev/null 2>&1 || command -v wget >/dev/null 2>&1 ||
	stop 'neither curl nor wget is here: have one installed, then try again. Nothing was installed'
echo "$me on $(uname -n), $arch"

step 'check who else logs in to this machine'
# Every account a person can log in with: listed ones, and those that own a
# home folder or a process here (a company directory does not list its own).
accounts() {
	getent passwd 2>/dev/null || cat /etc/passwd
}
account() {
	getent passwd "$1" 2>/dev/null || awk -F: -v u="$1" '$3 == u { print; exit }' /etc/passwd
}
uid_min=$(awk '$1 == "UID_MIN" { print $2; exit }' /etc/login.defs 2>/dev/null || true)
case "$uid_min" in
'' | *[!0-9]*) uid_min=1000 ;;
esac
others=''
for u in $({
	accounts | awk -F: '{ print $3 }'
	stat -c %u /home/* /proc/[0-9]* 2>/dev/null || true
} | sort -nu); do
	if [ "$u" -lt "$uid_min" ] || [ "$u" -eq 65534 ] || [ "$u" -eq "$uid" ]; then
		continue
	fi
	entry=$(account "$u" || true)
	case "$entry" in
	'' | */nologin | */false) continue ;;
	esac
	others="$others${others:+, }${entry%%:*}"
done
directory=''
if grep -Eq '^passwd:.*[[:space:]](ldap|winbind|nis|nisplus)([[:space:]]|$)' /etc/nsswitch.conf 2>/dev/null ||
	systemctl is-active --quiet sssd.service 2>/dev/null; then
	directory=1
fi
if [ -n "$others" ]; then
	who="other people can log in here: $others"
elif [ -n "$directory" ]; then
	who='logins here come from a company directory, so other people can log in'
else
	who=''
fi
if [ -z "$who" ]; then
	echo "only $me"
elif [ "$CAPROCK_TRUST_OTHERS" = 1 ]; then
	echo "$who. You said you trust them"
else
	stop "$who. Caprock takes anyone on this machine for its owner, so they could start agents as $me. Nothing was installed. If you trust them all, tick that on the computer you work on and set it up again"
fi

BIN="$HOME/.local/bin"
PATH="$BIN:$PATH"
export PATH
if [ -z "${XDG_RUNTIME_DIR:-}" ] && [ -d "/run/user/$uid" ]; then
	XDG_RUNTIME_DIR="/run/user/$uid"
	export XDG_RUNTIME_DIR
fi
running() {
	caprock status --json 2>/dev/null | grep -q '"pid"'
}
started() {
	i=0
	until running; do
		i=$((i + 1))
		[ "$i" -le 60 ] || return 1
		sleep 1
	done
}
lingers() {
	[ -e "/var/lib/systemd/linger/$me" ] || [ "$(loginctl show-user "$me" --property=Linger --value 2>/dev/null || true)" = yes ]
}

note=''
if running; then
	step 'Caprock already runs here for this user: using it as it is'
	caprock version
else
	step "install Caprock $CAPROCK_VERSION into $BIN"
	work=$(mktemp -d "$HOME/.caprock-setup.XXXXXX")
	fetch() {
		if command -v curl >/dev/null 2>&1; then
			curl -fsSL --retry 3 -o "$2" "$1"
		else
			wget -q -O "$2" "$1"
		fi
	}
	archive="caprock_${CAPROCK_VERSION}_linux_${arch}.tar.gz"
	fetch "$CAPROCK_DOWNLOAD/$archive" "$work/$archive" || stop "could not download $archive. Nothing was installed"
	if [ -z "$CAPROCK_MINISIGN_KEY" ]; then
		echo 'signature: not checked, this release has no signed Linux archives'
	elif command -v minisign >/dev/null 2>&1; then
		fetch "$CAPROCK_DOWNLOAD/$archive.minisig" "$work/$archive.minisig" || stop "could not download the signature of $archive. Nothing was installed"
		minisign -V -q -P "$CAPROCK_MINISIGN_KEY" -m "$work/$archive" -x "$work/$archive.minisig" ||
			stop "the signature of $archive does not match Caprock's key. Nothing was installed"
		echo 'signature: good'
	else
		echo 'signature: not checked, minisign is not on this machine'
	fi
	echo "$sha  $work/$archive" | sha256sum -c - >/dev/null 2>&1 ||
		stop "the SHA-256 of $archive is not the one the computer you work on read. Nothing was installed"
	echo 'SHA-256: good'
	tar -xzf "$work/$archive" -C "$work" caprock caprock-hook caprock-pty-host
	got=$("$work/caprock" version)
	case "$got" in
	"caprock $CAPROCK_VERSION "*) echo "$got" ;;
	*) stop "the downloaded Caprock says \"$got\", not $CAPROCK_VERSION. Nothing was installed" ;;
	esac
	mkdir -p "$BIN"
	for f in caprock-pty-host caprock-hook caprock; do
		chmod 0755 "$work/$f"
		mv -f "$work/$f" "$BIN/$f"
	done
	rm -rf "$work"
	work=''

	step 'add its hooks to the Claude Code settings of this user'
	caprock hooks install

	step 'start it, and keep it running after you log out'
	# This user's own flag. Where the system wants an administrator for it,
	# it says no at once: no password is asked for.
	lingers || loginctl --no-ask-password enable-linger >/dev/null 2>&1 </dev/null || true
	if lingers && systemctl --user show --property=Version >/dev/null 2>&1; then
		caprock service install
	else
		# Without the flag a service ends at logout; a program started this
		# way stays, until the machine restarts.
		caprock up --no-open --no-hooks
		if command -v loginctl >/dev/null 2>&1; then
			note="Caprock runs here until this machine restarts. To have it come back by itself, an administrator runs once: loginctl enable-linger $me
and then you, here: caprock down; caprock service install"
		else
			note='Caprock runs here until this machine restarts. After a restart, start it with: ~/.local/bin/caprock up'
		fi
	fi
	if ! started; then
		if awk '$4 == "0A" && $2 ~ /:58F8$/ { found = 1 } END { exit !found }' /proc/net/tcp 2>/dev/null; then
			why="another program here already uses Caprock's port, 22776: perhaps another person's Caprock"
		else
			why='its log is in ~/.config/caprock'
		fi
		caprock service uninstall >/dev/null 2>&1 || true
		stop "Caprock is installed but did not start: $why"
	fi
fi

step 'link it to the computer you work on'
n=0
until printf '%s\n' "$CAPROCK_JOIN_KEY" | caprock join; do
	n=$((n + 1))
	[ "$n" -lt 3 ] || stop 'could not link: Caprock is installed and running here. On the computer you work on, set it up again'
	echo 'trying again in 20 s'
	sleep 20
done

STEP='done'
echo
echo '==> caprock setup: done. Nothing else on this machine was changed.'
if [ -n "$note" ]; then
	echo "$note"
fi
echo 'To remove it from here: caprock service uninstall; caprock down; caprock hooks uninstall; rm ~/.local/bin/caprock ~/.local/bin/caprock-hook ~/.local/bin/caprock-pty-host'
} </dev/null
