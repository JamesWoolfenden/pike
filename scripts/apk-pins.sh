#!/usr/bin/env bash
# Keep the Dockerfile's strict `apk add pkg=version` pins installable.
#
# Alpine's package repository keeps only the newest build of each package per
# release branch, so a pinned version disappears as soon as Alpine ships a fix,
# even if the base image digest is unchanged. This script asks the pinned
# runtime base image which version of each pinned package is installable now.
#
# Usage:
#   scripts/apk-pins.sh          # check: exit 1 if any pin is no longer installable
#   scripts/apk-pins.sh --update # rewrite the pins in the Dockerfile in place
#
# Requires docker. DOCKERFILE overrides the file (default: ./Dockerfile).
set -euo pipefail

mode="check"
case "${1:-}" in
"") ;;
--update) mode="update" ;;
-h | --help)
	sed -n '2,13p' "$0"
	exit 0
	;;
*)
	echo "unknown argument: $1" >&2
	exit 2
	;;
esac

dockerfile="${DOCKERFILE:-Dockerfile}"

# The runtime stage is the last FROM; its image is where `apk add` runs.
image="$(awk 'toupper($1) == "FROM" { img = $2 } END { print img }' "$dockerfile")"
if [[ -z "$image" ]]; then
	echo "no FROM found in $dockerfile" >&2
	exit 2
fi

# Collect name=version tokens from the `apk add` line (bash 3.2 safe: no mapfile).
pins=()
while IFS= read -r pin; do
	pins+=("$pin")
done < <(grep -E 'apk add' "$dockerfile" | grep -oE '[a-z0-9][a-z0-9._+-]*=[0-9][^[:space:]\\]*')
if [[ ${#pins[@]} -eq 0 ]]; then
	echo "no pinned apk packages found in $dockerfile" >&2
	exit 2
fi

names=()
for pin in "${pins[@]}"; do
	names+=("${pin%%=*}")
done

# One container run: refresh the index and print "name version" per package.
# shellcheck disable=SC2016 # expanded inside the container, not here
available="$(docker run --rm "$image" sh -c '
	apk update -q >/dev/null 2>&1 || exit 3
	for name in "$@"; do
		found="$(apk search -x "$name" | head -n1)"
		echo "$name ${found#"$name"-}"
	done
' sh "${names[@]}")"

stale=0
for pin in "${pins[@]}"; do
	name="${pin%%=*}"
	pinned="${pin#*=}"
	current="$(awk -v n="$name" '$1 == n { print $2 }' <<<"$available")"

	if [[ -z "$current" ]]; then
		echo "ERROR: $name is not available in $image" >&2
		exit 1
	fi

	if [[ "$pinned" == "$current" ]]; then
		echo "ok      $name=$pinned"
		continue
	fi

	stale=1
	echo "stale   $name=$pinned -> $current"
	if [[ "$mode" == "update" ]]; then
		# Escaped match on " name=version" (pins are space-separated) so only
		# that token changes. Portable across GNU and BSD sed.
		old="$(printf '%s' "$name=$pinned" | sed 's/[.[\*^$/]/\\&/g')"
		sed -i.bak "s/ ${old}/ ${name}=${current}/" "$dockerfile"
		rm -f "$dockerfile.bak"
	fi
done

if [[ "$stale" -eq 1 && "$mode" == "check" ]]; then
	echo "apk pins are stale; run: make apk-pins" >&2
	exit 1
fi

if [[ "$stale" -eq 1 ]]; then
	echo "updated pins in $dockerfile"
fi
