#!/usr/bin/env bash
# Builds localcode for macOS: one universal binary (arm64 and amd64) with
# the desktop window in it, packed two ways.
#
#   localcode-$VERSION-darwin-universal.tar.gz      the binary, as "localcode"
#   LocalCode-$VERSION-darwin-universal-app.tar.gz  LocalCode.app around it
#
# They are the same program. scripts/install.sh installs the .app and links
# ~/.local/bin/localcode to the binary inside it, so the command in a
# terminal (the TUI) and the Dock icon (the window) are one install. The
# updater installs the bare binary over whichever file is running, which
# for that install is the one inside the .app.
#
# The window links WKWebView through CGo, so this runs on macOS only, and
# each architecture is built here with clang's -arch: CGo does not
# cross-compile from another OS.
#
# The binary is ad-hoc signed and the .app is not signed. Apple Silicon
# runs no arm64 code without a signature, and that signature is inside the
# binary, so an update that replaces the binary brings its own. A signed
# bundle would seal the binary's hash into the bundle and every update
# would break the seal. Gatekeeper only assesses files a browser marks as
# downloaded: an .app downloaded through Safari needs right-click and Open
# once; one written by install.sh or by the updater does not.
set -euo pipefail

VERSION="${1:-0.1.0}"
DIST="${2:-dist}"
APP_NAME="LocalCode"
BIN_NAME="localcode"
LDFLAGS="-s -w -X main.version=${VERSION}"
# The oldest macOS the binary loads on: Go 1.26's own minimum. A CGo build
# otherwise takes the version of the SDK it was built with, and a release
# built on the newest macOS would refuse to start on every older one.
MIN_MACOS="12.0"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [ "$(uname)" != "Darwin" ]; then
	echo "package-mac.sh must run on macOS: the desktop window is a CGo build, which does not cross-compile" >&2
	exit 1
fi
command -v clang >/dev/null 2>&1 || {
	echo "package-mac.sh needs clang: xcode-select --install" >&2
	exit 1
}

OUT="$DIST/mac"
rm -rf "$OUT"
mkdir -p "$OUT"

export MACOSX_DEPLOYMENT_TARGET="$MIN_MACOS"
for arch in arm64 amd64; do
	clang_arch="$arch"
	[ "$arch" = amd64 ] && clang_arch=x86_64
	echo "==> building darwin/$arch (-tags gui, clang -arch $clang_arch)"
	CGO_ENABLED=1 GOOS=darwin GOARCH="$arch" \
		CGO_CFLAGS="-arch $clang_arch -mmacosx-version-min=$MIN_MACOS" \
		CGO_LDFLAGS="-arch $clang_arch -mmacosx-version-min=$MIN_MACOS" \
		go build -tags gui -ldflags "$LDFLAGS" -o "$OUT/${BIN_NAME}-$arch" ./cmd/localcode
done

echo "==> lipo -> universal binary, ad-hoc signed"
lipo -create -output "$OUT/${BIN_NAME}" "$OUT/${BIN_NAME}-amd64" "$OUT/${BIN_NAME}-arm64"
rm "$OUT/${BIN_NAME}-amd64" "$OUT/${BIN_NAME}-arm64"
chmod +x "$OUT/${BIN_NAME}"
# After lipo, and nothing edits the file after this.
codesign --force --sign - "$OUT/${BIN_NAME}"

echo "==> checking the binary"
archs="$(lipo -archs "$OUT/${BIN_NAME}")"
for arch in x86_64 arm64; do
	case " $archs " in
	*" $arch "*) ;;
	*) echo "package-mac.sh: the binary holds \"$archs\", with no $arch" >&2; exit 1 ;;
	esac
done
codesign --verify --strict "$OUT/${BIN_NAME}"
for arch in x86_64 arm64; do
	minos="$(otool -arch "$arch" -l "$OUT/${BIN_NAME}" | awk '/LC_BUILD_VERSION/{f=1} f&&$1=="minos"{print $2; exit}')"
	if [ "$minos" != "$MIN_MACOS" ]; then
		echo "package-mac.sh: the $arch slice needs macOS ${minos:-?}, not $MIN_MACOS" >&2
		exit 1
	fi
done
got="$("$OUT/${BIN_NAME}" version)"
if [ "$got" != "$VERSION" ]; then
	echo "package-mac.sh: the binary says \"$got\", not $VERSION" >&2
	exit 1
fi

# Without macOS metadata: no ._ files and no extended attributes in the
# archives, which GNU tar warns about on every extraction and writes out as
# files of their own. The same flags as package-linux.sh.
pack() {
	COPYFILE_DISABLE=1 tar --no-mac-metadata --no-xattrs -C "$OUT" -czf "$1" "$2"
	listing="$(tar -tzf "$1")"
	case "$listing" in
	._* | *$'\n'._* | *"/._"*)
		echo "package-mac.sh: $1 carries macOS metadata files" >&2
		exit 1
		;;
	esac
}

echo "==> packaging raw binary tar.gz"
pack "$OUT/${BIN_NAME}-${VERSION}-darwin-universal.tar.gz" "${BIN_NAME}"

echo "==> building ${APP_NAME}.app bundle"
APP="$OUT/${APP_NAME}.app"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS"
cp "$OUT/${BIN_NAME}" "$APP/Contents/MacOS/${BIN_NAME}-bin"

# The icon. A bundle with no icon file and no CFBundleIconFile in its
# Info.plist is drawn with the generic application icon by Finder, the Dock
# and Launchpad. The .icns is committed; build/icon/make-icns.sh renders it
# from the SVGs, and cmd/localcode/macicon_test.go fails if this step goes
# missing. A missing file stops the build here (set -e) rather than
# shipping a plain icon.
mkdir -p "$APP/Contents/Resources"
cp "$ROOT/build/icon/localcode.icns" "$APP/Contents/Resources/AppIcon.icns"

# Entry point: the binary with --gui, so a launch from the Dock or Finder
# opens the window. exec keeps it the app's process, so the Dock and the
# window belong to the bundle. The binary is localcode-bin, not localcode,
# because the default APFS volume does not tell LocalCode from localcode.
#
# "$@" is forwarded so the bundle can still be given flags:
#   open -a LocalCode --args --config /path/to/config.json
cat > "$APP/Contents/MacOS/${APP_NAME}" <<'LAUNCHER'
#!/bin/bash
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
exec "$DIR/localcode-bin" --gui "$@"
LAUNCHER
chmod +x "$APP/Contents/MacOS/${APP_NAME}"

# No CFBundleVersion or CFBundleShortVersionString. An update replaces the
# binary and nothing else, so a version written here would name the release
# the .app was installed from, not the one running. The version is
# `localcode version`.
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>${APP_NAME}</string>
	<key>CFBundleDisplayName</key>
	<string>${APP_NAME}</string>
	<key>CFBundleIdentifier</key>
	<string>dev.localcode.gui</string>
	<key>CFBundleExecutable</key>
	<string>${APP_NAME}</string>
	<key>CFBundleIconFile</key>
	<string>AppIcon</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>LSMinimumSystemVersion</key>
	<string>${MIN_MACOS}</string>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
PLIST

pack "$OUT/${APP_NAME}-${VERSION}-darwin-universal-app.tar.gz" "${APP_NAME}.app"

echo "==> done: $OUT"
ls -la "$OUT"
