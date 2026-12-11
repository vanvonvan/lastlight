#!/bin/bash
# Makes the downloads for a release in dist/. Run it with `make dist`, on macOS,
# which also provides the tools to make a Mac app.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?usage: packaging/dist.sh VERSION}

work=$(mktemp -d)
out=dist/$version
mkdir -p "$out"

build() { # os arch file
	echo "Building for $1 $2"
	CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "-s -w -X main.Version=$version" -o "$3" .
}

# The licences of everything that is inside the program.
notices=$work/THIRD-PARTY-LICENSES.txt
{
	echo "Lastlight contains the following software and fonts."
	for target in darwin linux; do
		CGO_ENABLED=0 GOOS=$target go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' .
	done | sort -u | while read -r path ver dir; do
		printf '\n\n======== %s %s ========\n\n' "$path" "$ver"
		cat "$dir"/LICENSE*
	done
	printf '\n\n======== Go ========\n\n'
	goroot=$(go env GOROOT)
	cat "$goroot/LICENSE" 2> /dev/null || cat "$goroot/../LICENSE" # Homebrew keeps it one folder up
	for font in internal/ui/fonts/*-OFL.txt; do
		printf '\n\n======== %s ========\n\n' "$(basename "$font" -OFL.txt)"
		cat "$font"
	done
} > "$notices"

# One Mac app for Apple Silicon and Intel.
build darwin arm64 "$work/lastlight-arm64"
build darwin amd64 "$work/lastlight-amd64"
lipo -create -output "$work/lastlight" "$work/lastlight-arm64" "$work/lastlight-amd64"
packaging/app.sh "$work/lastlight" "$version" "$work/Lastlight.app" "$notices"
ditto -c -k --keepParent "$work/Lastlight.app" "$out/Lastlight-$version-macos.zip"

# Linux
for pair in amd64:x86_64 arm64:arm64; do
	name=Lastlight-$version-linux-${pair#*:}
	mkdir "$work/$name"
	build linux "${pair%:*}" "$work/$name/lastlight"
	cp LICENSE "$notices" "$work/$name/"
	sips -z 256 256 assets/icon.png --out "$work/$name/lastlight.png" > /dev/null
	COPYFILE_DISABLE=1 tar --no-xattrs --uid 0 --gid 0 -czf "$out/$name.tar.gz" -C "$work" "$name"
done

(cd "$out" && shasum -a 256 Lastlight-"$version"-* > SHA256SUMS.txt)
echo
ls -lh "$out"
