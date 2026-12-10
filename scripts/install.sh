#!/bin/sh
# Installs localcode for your own user. No root, no package manager.
#
# On Linux it puts one static binary in ~/.local/bin, the directory
# Ubuntu's own ~/.profile already adds to PATH when it exists. The .deb is
# the better answer when you have root: it upgrades in place and
# uninstalls cleanly.
#
# On macOS it installs LocalCode.app (the desktop window, in the Dock) and
# makes ~/.local/bin/localcode a link to the program inside it, so the
# command and the app are one install that updates once.
#
#   curl -fsSL https://raw.githubusercontent.com/dennis2lee/localcode/main/scripts/install.sh | sh
#
# Options (pass them after "| sh -s --"):
#   --version x.y.z   install that release instead of the latest
#   --dir PATH        put the command somewhere else (default ~/.local/bin)
#   --uninstall       remove what this script installed
# LOCALCODE_APP_DIR names the folder for LocalCode.app on macOS.
set -eu

REPO="${LOCALCODE_REPO:-dennis2lee/localcode}"
API="${LOCALCODE_API:-https://api.github.com}"
DIR="${LOCALCODE_DIR:-$HOME/.local/bin}"
VERSION=""
UNINSTALL=0

while [ $# -gt 0 ]; do
	case "$1" in
	--version) VERSION="${2:-}"; shift 2 ;;
	--version=*) VERSION="${1#*=}"; shift ;;
	--dir) DIR="${2:-}"; shift 2 ;;
	--dir=*) DIR="${1#*=}"; shift ;;
	--uninstall) UNINSTALL=1; shift ;;
	-h|--help) awk 'NR > 1 && !/^#/ { exit } NR > 1 { sub(/^# ?/, ""); print }' "$0"; exit 0 ;;
	*) echo "install.sh: unknown option $1" >&2; exit 2 ;;
	esac
done

die() { echo "install.sh: $*" >&2; exit 1; }

if [ "$UNINSTALL" = 1 ]; then
	# The app the command links into, on macOS.
	if [ -L "$DIR/localcode" ]; then
		TARGET="$(readlink "$DIR/localcode")"
		# Absolute only: this script makes no other kind, and a relative
		# target would be read from this directory, not the link's.
		case "$TARGET" in
		/*/LocalCode.app/Contents/MacOS/localcode-bin)
			APP="${TARGET%/Contents/MacOS/localcode-bin}"
			if [ -e "$APP" ] || [ -L "$APP" ]; then
				rm -rf "$APP"
				echo "removed $APP"
			fi
			;;
		esac
	fi
	if [ -e "$DIR/localcode" ] || [ -L "$DIR/localcode" ]; then
		rm -f "$DIR/localcode"
		echo "removed $DIR/localcode"
	else
		echo "nothing installed at $DIR/localcode"
	fi
	echo "your config and sessions are in ~/.localcode and were left alone"
	exit 0
fi

# fetch URL -> stdout. curl on most machines, wget on the ones that ship
# without it; both are checked because a container image usually has
# exactly one of them.
if command -v curl >/dev/null 2>&1; then
	fetch() { curl -fsSL "$1"; }
	fetch_to() { curl -fsSL -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
	fetch() { wget -qO- "$1"; }
	fetch_to() { wget -qO "$2" "$1"; }
else
	die "neither curl nor wget is installed"
fi

case "$(uname -s)" in
Linux) OS=linux ;;
Darwin) OS=darwin ;;
*) die "no build for $(uname -s) — see https://github.com/$REPO/releases" ;;
esac

case "$(uname -m)" in
x86_64|amd64) ARCH=amd64 ;;
aarch64|arm64) ARCH=arm64 ;;
*) die "no build for $(uname -m) — see https://github.com/$REPO/releases" ;;
esac

# The app this installs on macOS updates itself as the user who runs it,
# which it cannot do in a bundle root owns.
if [ "$OS" = darwin ] && [ "$(id -u)" = 0 ]; then
	die "run this as yourself, not as root: LocalCode.app updates itself as the user who runs it"
fi

if [ -n "$VERSION" ]; then
	REL_URL="$API/repos/$REPO/releases/tags/v$VERSION"
else
	REL_URL="$API/repos/$REPO/releases/latest"
fi

JSON="$(fetch "$REL_URL")" || die "could not reach $REL_URL"
TAG="$(printf '%s' "$JSON" | tr ',' '\n' | grep '"tag_name"' | head -1 | sed 's/.*: *"//;s/".*//')"
[ -n "$TAG" ] || die "no release found at $REL_URL"
VERSION="${TAG#v}"
# Releases before 0.200.0 have no window in their LocalCode.app, and their
# updater does not write inside one: those install the command alone, as
# they did.
MAC_APP=0
if [ "$OS" = darwin ]; then
	MAC_APP=1
	case "$VERSION" in
	0.[0-9].* | 0.[0-9][0-9].* | 0.1[0-9][0-9].*) MAC_APP=0 ;;
	esac
fi
if [ "$MAC_APP" = 1 ]; then
	# One universal program, in the .app the command links into.
	ASSET="LocalCode-$VERSION-darwin-universal-app.tar.gz"
elif [ "$OS" = darwin ]; then
	ASSET="localcode-$VERSION-darwin-universal.tar.gz"
else
	ASSET="localcode-$VERSION-linux-$ARCH.tar.gz"
fi

# The URL is matched by the asset's own file name, and cut out with a
# pattern anchored on the field name: a greedy ".*:" would eat the "https:"
# in the value itself.
URL="$(printf '%s' "$JSON" | tr ',' '\n' | grep '"browser_download_url"' | grep "/$ASSET\"" | head -1 | sed 's/.*"browser_download_url":[[:space:]]*"//;s/".*//')"
[ -n "$URL" ] || die "release $TAG has no $ASSET"

# GitHub publishes a SHA-256 per asset. It sits in the same asset object,
# before that asset's download URL, so the last digest seen before our URL
# is ours.
DIGEST="$(printf '%s' "$JSON" | tr ',' '\n' | awk -v want="/$ASSET" '
	/"digest"/ { d = $0 }
	index($0, want) && /browser_download_url/ { print d; exit }
' | sed 's/.*sha256://;s/[^0-9a-fA-F].*//')"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT INT TERM

echo "==> downloading localcode $VERSION ($OS/$ARCH)"
fetch_to "$URL" "$TMP/$ASSET" || die "download failed: $URL"

if [ -n "$DIGEST" ]; then
	if command -v sha256sum >/dev/null 2>&1; then
		GOT="$(sha256sum "$TMP/$ASSET" | cut -d' ' -f1)"
	elif command -v shasum >/dev/null 2>&1; then
		GOT="$(shasum -a 256 "$TMP/$ASSET" | cut -d' ' -f1)"
	else
		GOT=""
		echo "    (no sha256sum or shasum here, so the download is unverified)"
	fi
	if [ -n "$GOT" ] && [ "$GOT" != "$DIGEST" ]; then
		die "checksum mismatch: expected $DIGEST, got $GOT"
	fi
else
	echo "    (this release publishes no checksum, so the download is unverified)"
fi

# Releases up to 0.50.0 were packed on a Mac with macOS extended
# attributes still in them, and GNU tar prints a line about each one
# ("Ignoring unknown extended header keyword ...") in the middle of the
# install, where it reads as a failure. Newer archives do not carry them;
# this silences that one warning for the older ones. GNU tar only: BSD
# tar has no --warning and does not complain in the first place.
TAR_QUIET=""
if tar --warning=no-unknown-keyword --version >/dev/null 2>&1; then
	TAR_QUIET="--warning=no-unknown-keyword"
fi
mkdir -p "$DIR" || die "cannot create $DIR"
[ ! -d "$DIR/localcode" ] || die "$DIR/localcode is a directory"

if [ "$MAC_APP" = 1 ]; then
	tar $TAR_QUIET -xzf "$TMP/$ASSET" -C "$TMP" LocalCode.app || die "the archive has no LocalCode.app in it"
	"$TMP/LocalCode.app/Contents/MacOS/localcode-bin" version >/dev/null 2>&1 ||
		die "the downloaded LocalCode.app does not run on this Mac"

	# Where the app already is, so the Dock keeps finding it; else
	# /Applications when this user can write it; else ~/Applications.
	if [ -n "${LOCALCODE_APP_DIR:-}" ]; then
		APP_DIR="$LOCALCODE_APP_DIR"
	elif [ -d /Applications/LocalCode.app ]; then
		APP_DIR=/Applications
	elif [ -d "$HOME/Applications/LocalCode.app" ]; then
		APP_DIR="$HOME/Applications"
	elif [ -w /Applications ]; then
		APP_DIR=/Applications
	else
		APP_DIR="$HOME/Applications"
	fi
	mkdir -p "$APP_DIR" || die "cannot create $APP_DIR"
	# Absolute, because the link on PATH is made to it.
	APP_DIR="$(CDPATH= cd -- "$APP_DIR" && pwd)" || die "cannot use $APP_DIR"
	APP="$APP_DIR/LocalCode.app"
	NEW="$APP_DIR/.LocalCode.app.new.$$"
	OLD="$APP_DIR/.LocalCode.app.old.$$"
	# The command is a link to the program in the app, made first: a
	# folder it cannot be written in stops the install before the app is
	# replaced.
	LINK="$DIR/.localcode.new.$$"
	ln -s "$APP/Contents/MacOS/localcode-bin" "$LINK" || die "cannot write $DIR"
	rm -rf "$NEW"
	cp -R "$TMP/LocalCode.app" "$NEW" || { rm -rf "$NEW"; rm -f "$LINK"; die "cannot write $APP_DIR"; }
	# The old one moved aside before the new one takes the name, and
	# removed after: a LocalCode.app that is running keeps its files.
	if [ -e "$APP" ] || [ -L "$APP" ]; then
		mv "$APP" "$OLD" || { rm -rf "$NEW"; rm -f "$LINK"; die "cannot replace $APP"; }
	fi
	if ! mv "$NEW" "$APP"; then
		if [ -e "$OLD" ] || [ -L "$OLD" ]; then mv "$OLD" "$APP"; fi
		rm -rf "$NEW"
		rm -f "$LINK"
		die "cannot write $APP"
	fi
	# Renamed into place over whatever was there.
	if ! mv -f "$LINK" "$DIR/localcode"; then
		rm -f "$LINK"
		rm -rf "$APP"
		if [ -e "$OLD" ] || [ -L "$OLD" ]; then mv "$OLD" "$APP"; fi
		die "cannot write $DIR/localcode"
	fi
	rm -rf "$OLD"
	echo "==> installed $APP ($("$DIR/localcode" version 2>/dev/null || echo "$VERSION"))"
	echo "    $DIR/localcode is a link to the program inside it"
else
	tar $TAR_QUIET -xzf "$TMP/$ASSET" -C "$TMP" localcode || die "the archive has no localcode binary in it"
	# Run before it replaces anything, as the app is above: a download
	# that passed its checksum and does not run here would otherwise be
	# installed over one that does. (Found by review.)
	chmod 0755 "$TMP/localcode"
	"$TMP/localcode" version >/dev/null 2>&1 ||
		die "the downloaded localcode does not run on this computer"
	# Written beside the target and renamed into place: rename is atomic,
	# so a localcode that is running right now keeps the file it started
	# from instead of being replaced halfway through.
	cp "$TMP/localcode" "$DIR/.localcode.new.$$"
	chmod 0755 "$DIR/.localcode.new.$$"
	mv "$DIR/.localcode.new.$$" "$DIR/localcode" || die "cannot write $DIR/localcode"
	echo "==> installed $DIR/localcode ($("$DIR/localcode" version 2>/dev/null || echo "$VERSION"))"
fi

case ":$PATH:" in
*":$DIR:"*) ;;
*)
	# The file the login shell reads: zsh is the default on macOS and
	# never reads ~/.bashrc, so the line used to be one a Mac ignored.
	case "${SHELL:-}" in
	*/zsh) RC="$HOME/.zshrc" ;;
	*) RC="$HOME/.bashrc" ;;
	esac
	echo
	echo "$DIR is not on your PATH. Add it, then open a new terminal:"
	echo
	echo "    echo 'export PATH=\"$DIR:\$PATH\"' >> $RC"
	echo
	echo "(Ubuntu's own ~/.profile puts ~/.local/bin on PATH, but only from"
	echo " the next login.)"
	;;
esac

if [ ! -f "$HOME/.localcode/config.json" ]; then
	echo
	echo "Next: write ~/.localcode/config.json. A minimal one for each kind of"
	echo "model is in https://github.com/$REPO#first-run"
fi
