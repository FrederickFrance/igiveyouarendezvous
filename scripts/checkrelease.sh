#!/bin/sh
# Checks that a tag can be released: its version is the one the program
# says (cmd/igiveyouarendezvous/version.go) and CHANGELOG.md has a section
# for it, the notes of the release. A tag pushed on the wrong commit, or
# before its section was written, stops here rather than publishing a
# release that says another version, or notes made up from the commits.
#
#   scripts/checkrelease.sh v0.50.0
set -eu

tag=${1:?usage: scripts/checkrelease.sh <tag>}
version=${tag#v}
root=$(cd "$(dirname "$0")/.." && pwd)

said=$(sed -n 's/^[[:space:]]*version[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' "$root/cmd/igiveyouarendezvous/version.go")
if [ "$said" != "$version" ]; then
	echo "the tag $tag is not the version of the program, $said (cmd/igiveyouarendezvous/version.go)" >&2
	exit 1
fi

if [ -z "$(sh "$root/scripts/notes.sh" "$tag")" ]; then
	echo "CHANGELOG.md has no section for $version: the notes of the release" >&2
	exit 1
fi
