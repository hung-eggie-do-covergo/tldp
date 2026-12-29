#!/bin/sh
# Installs the latest release of tldp, and its skill if Claude Code is here.
set -eu

from=${TLDP_FROM_URL:-https://github.com/hung-eggie-do-covergo/tldp/releases/latest/download}
bin=${PREFIX:-$HOME/.local}/bin
skill=${SKILL:-$HOME/.claude/skills/tldp}

main() {
	case $(uname -s) in
		Darwin) os=darwin ;;
		Linux) os=linux ;;
		*) echo "tldp runs on macOS and Linux" >&2; exit 1 ;;
	esac
	case $(uname -m) in
		arm64 | aarch64) arch=arm64 ;;
		x86_64 | amd64) arch=amd64 ;;
		*) echo "no build for $(uname -m); build it from source with: make install" >&2; exit 1 ;;
	esac
	file=tldp-$os-$arch.tar.gz

	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	curl -fsSL -o "$tmp/$file" "$from/$file"
	curl -fsSL -o "$tmp/all" "$from/checksums.txt"
	want=$(grep " $file\$" "$tmp/all" | cut -d ' ' -f 1)
	got=$(if command -v sha256sum > /dev/null; then sha256sum "$tmp/$file"; else shasum -a 256 "$tmp/$file"; fi | cut -d ' ' -f 1)
	if [ -z "$want" ] || [ "$got" != "$want" ]; then echo "$file does not match its checksum, nothing installed" >&2; exit 1; fi
	tar -xzf "$tmp/$file" -C "$tmp"

	mkdir -p "$bin"
	install -m 755 "$tmp/tldp" "$bin/tldp.new"
	mv "$bin/tldp.new" "$bin/tldp"
	if [ -d "$HOME/.claude" ]; then mkdir -p "$skill" && "$bin/tldp" skill > "$skill/SKILL.md"; fi
	for other in "$HOME/.agents/skills/tldp/SKILL.md" "$HOME/.config/opencode/skills/tldp/SKILL.md"; do
		if [ -f "$other" ]; then "$bin/tldp" skill > "$other"; fi
	done
	echo "installed $("$bin/tldp" --version) in $bin"
	if [ -d "$HOME/.claude" ]; then echo "run 'tldp hooks' once, so Claude Code remembers its pane and reads notes it missed"; fi
	echo "for another agent than Claude Code: https://github.com/hung-eggie-do-covergo/tldp#set-up-your-agent"
	case ":$PATH:" in *":$bin:"*) ;; *) echo "add $bin to your PATH to use it" ;; esac
}

main # last, so a download that stops halfway runs nothing
