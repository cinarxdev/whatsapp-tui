#!/bin/sh

set -eu

repo="cinarxdev/whatsapp-tui"
dir="${WATUI_DIR:-$HOME/.local/bin}"

fail() {
	echo "watui: $*" >&2
	exit 1
}

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
MINGW* | MSYS* | CYGWIN*) fail "on Windows use install.ps1 instead" ;;
*) fail "no build for $(uname -s)" ;;
esac

case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) fail "no build for $(uname -m)" ;;
esac

name="watui_${os}_${arch}.tar.gz"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

download() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$1" -o "$2"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$2" "$1"
	else
		fail "needs curl or wget"
	fi
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

if [ -n "${WATUI_ARCHIVE:-}" ]; then
	cp "$WATUI_ARCHIVE" "$work/$name"
else
	if [ -n "${WATUI_VERSION:-}" ]; then
		base="https://github.com/$repo/releases/download/$WATUI_VERSION"
	else
		base="https://github.com/$repo/releases/latest/download"
	fi
	echo "Downloading $name"
	download "$base/$name" "$work/$name"
	download "$base/checksums.txt" "$work/checksums.txt"
	want="$(awk -v n="$name" '{ f = $2; sub(/^\*/, "", f) } f == n { print $1 }' "$work/checksums.txt")"
	[ -n "$want" ] || fail "checksums.txt has no entry for $name"
	[ "$want" = "$(sha256 "$work/$name")" ] || fail "checksum mismatch for $name; nothing was installed"
fi

mkdir -p "$work/x"
tar -xzf "$work/$name" -C "$work/x"
[ -f "$work/x/watui" ] || fail "the archive has no watui"

mkdir -p "$dir"
new="$(mktemp "$dir/.watui.XXXXXX")"
cp "$work/x/watui" "$new"
chmod 755 "$new"
mv -f "$new" "$dir/watui"

echo
if v="$("$dir/watui" --version 2>/dev/null)"; then
	echo "Installed: $v"
else
	echo "Installed $dir/watui, but it did not start. Check that the download matches your system."
fi
command -v wacli >/dev/null 2>&1 || echo "watui needs wacli to reach WhatsApp: https://wacli.sh"
command -v ffplay >/dev/null 2>&1 || echo "Voice messages and videos need ffmpeg (brew install ffmpeg, or your package manager)."

case ":$PATH:" in
*":$dir:"*) echo "Type: watui        (or: watui --demo)" ;;
*)
	echo "$dir is not on your PATH. Add this line to your shell profile (~/.zshrc or ~/.bashrc):"
	echo "  export PATH=\"$dir:\$PATH\""
	;;
esac
