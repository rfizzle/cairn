#!/bin/sh
# Writes THIRD_PARTY_LICENSES: the licence text of every module the shipped
# binary links, each under a header naming the module. The file is generated
# at release (goreleaser's before hook) and never committed. A module with no
# licence file stops the release.
set -eu
out=${1:-THIRD_PARTY_LICENSES}
main=$(go list -m)
: >"$out"
go list -deps -f '{{with .Module}}{{.Path}} {{.Dir}}{{end}}' ./cmd/cairn | sort -u | while read -r path dir; do
	[ "$path" = "$main" ] && continue
	found=
	for f in "$dir"/LICENSE* "$dir"/LICENCE* "$dir"/COPYING* "$dir"/NOTICE*; do
		[ -f "$f" ] || continue
		found=1
		printf '================================================================\n%s/%s\n================================================================\n' "$path" "${f##*/}" >>"$out"
		cat "$f" >>"$out"
		printf '\n' >>"$out"
	done
	[ -n "$found" ] || { echo "third-party-licenses: no licence file in $path" >&2; exit 1; }
done
