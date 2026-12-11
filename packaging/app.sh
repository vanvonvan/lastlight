#!/bin/bash
# Wraps a built program in a Mac app, with its icon and a local signature.
set -euo pipefail
cd "$(dirname "$0")/.."
program=${1:?usage: packaging/app.sh PROGRAM VERSION APP [NOTICES]}
version=$2 app=$3 notices=${4:-}

icons=$(mktemp -d)/lastlight.iconset
mkdir -p "$icons" "$app/Contents/MacOS" "$app/Contents/Resources"
for s in 16 32 128 256 512; do
	sips -z $s $s assets/icon.png --out "$icons/icon_${s}x$s.png" > /dev/null
	sips -z $((s * 2)) $((s * 2)) assets/icon.png --out "$icons/icon_${s}x$s@2x.png" > /dev/null
done
iconutil -c icns "$icons" -o "$app/Contents/Resources/lastlight.icns"
cp "$program" "$app/Contents/MacOS/lastlight"
cp LICENSE ${notices:+"$notices"} "$app/Contents/Resources/"
sed "s/@VERSION@/$version/g" packaging/Info.plist > "$app/Contents/Info.plist"
codesign --force --sign - "$app"
