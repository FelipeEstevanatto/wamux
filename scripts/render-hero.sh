#!/usr/bin/env bash
# Renders docs/assets/hero.html to docs/assets/hero.png (2560x1280, the README
# banner and GitHub social preview). Needs a Chromium/Chrome binary: set CHROME,
# or have Playwright's headless shell installed. The fonts (Inter and JetBrains
# Mono, both SIL OFL) are downloaded to a temporary folder, not committed.
set -euo pipefail
cd "$(dirname "$0")/.."

chrome="${CHROME:-}"
if [ -z "$chrome" ]; then
	chrome="$(find "$HOME/.cache/ms-playwright" -name chrome-headless-shell -type f 2>/dev/null | head -1)"
fi
if [ -z "$chrome" ]; then
	for c in chromium chromium-browser google-chrome; do
		command -v "$c" >/dev/null && chrome="$(command -v "$c")" && break
	done
fi
[ -n "$chrome" ] || { echo "render-hero: set CHROME to a Chromium binary" >&2; exit 1; }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/fonts"
curl -fsSL -o "$work/inter.zip" https://github.com/rsms/inter/releases/download/v4.1/Inter-4.1.zip
curl -fsSL -o "$work/jbm.zip" https://github.com/JetBrains/JetBrainsMono/releases/download/v2.304/JetBrainsMono-2.304.zip
unzip -qjo "$work/inter.zip" InterVariable.ttf -d "$work/fonts"
unzip -qjo "$work/jbm.zip" fonts/ttf/JetBrainsMono-Regular.ttf fonts/ttf/JetBrainsMono-Bold.ttf -d "$work/fonts"
cp docs/assets/hero.html "$work/"

"$chrome" --headless --no-sandbox --hide-scrollbars --force-device-scale-factor=2 \
	--window-size=1280,640 --screenshot="$PWD/docs/assets/hero.png" "file://$work/hero.html" >/dev/null 2>&1
echo "render-hero: wrote docs/assets/hero.png"
