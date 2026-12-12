#!/bin/sh
# usage: floating-tags.sh <version>        the version without a leading v
#
# The floating tags are X.Y, X and latest.
#
# X.Y and X move only for a stable release, and only when that release is the
# highest stable version in its scope: the highest X.Y.* for X.Y and the highest
# X.* for X. Prerelease tags are ignored for both.
#
# latest follows the highest release of all, prereleases included, because this
# fork publishes its releases as prereleases of the upstream core version
# (0.1.0-beta5) and an image tagged latest should still exist. Releases compare
# as SemVer orders them, so 0.1.0 is above 0.1.0-beta5, and prerelease labels
# compare as version strings, so beta10 is above beta9.
#
# The existing releases come from the env var TAGS, space separated, when TAGS is
# set, even when it is set empty. Otherwise they come from `git tag --list 'v*'`.
# Tags that are not vMAJOR.MINOR.PATCH or vMAJOR.MINOR.PATCH-PRERELEASE are
# ignored. The version itself counts as released, so the answer is the same
# before and after its tag exists.
set -eu

usage() {
	echo "usage: $0 <version>" >&2
	exit 2
}

[ $# -eq 1 ] || usage
version=$1
printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' || usage

if [ "${TAGS+x}" = x ]; then
	tags=$TAGS
else
	tags=$(git tag --list 'v*')
fi

# highest is the highest release of all, prereleases included, as X.Y.Z or
# X.Y.Z-PRERELEASE. The core compares numerically; a stable release is above its
# own prereleases; prereleases compare dot-separated identifier by identifier,
# a numeric one below an alphanumeric one and a shorter list below a longer one
# it begins, as SemVer has it. Alphanumeric identifiers compare in natural
# order, runs of digits as numbers, so beta10 is above beta9 where SemVer would
# compare them as text.
highest=$(
	{
		for tag in $tags; do
			printf '%s\n' "$tag"
		done
		printf 'v%s\n' "$version"
	} | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' | sed -e 's/^v//' | awk '
	function cmpnum(a, b) { a += 0; b += 0; return a < b ? -1 : (a > b ? 1 : 0) }
	# natural compares two strings run by run, digits as numbers.
	function natural(a, b,    ra, rb, c) {
		while (a != "" && b != "") {
			if (match(a, /^[0-9]+/)) { ra = substr(a, 1, RLENGTH) } else { match(a, /^[^0-9]+/); ra = substr(a, 1, RLENGTH) }
			if (match(b, /^[0-9]+/)) { rb = substr(b, 1, RLENGTH) } else { match(b, /^[^0-9]+/); rb = substr(b, 1, RLENGTH) }
			if (ra ~ /^[0-9]/ && rb ~ /^[0-9]/) { c = cmpnum(ra, rb) }
			else if (ra ~ /^[0-9]/) { c = -1 }
			else if (rb ~ /^[0-9]/) { c = 1 }
			else { c = ra < rb ? -1 : (ra > rb ? 1 : 0) }
			if (c != 0) return c
			a = substr(a, length(ra) + 1); b = substr(b, length(rb) + 1)
		}
		return a == "" ? (b == "" ? 0 : -1) : 1
	}
	function ident(a, b,    na, nb) {
		na = (a ~ /^[0-9]+$/); nb = (b ~ /^[0-9]+$/)
		if (na && nb) return cmpnum(a, b)
		if (na) return -1
		if (nb) return 1
		return natural(a, b)
	}
	# compare orders two releases: -1, 0 or 1.
	function compare(a, b,    ca, cb, pa, pb, x, y, i, n, m, c, at) {
		at = index(a, "-"); if (at) { pa = substr(a, at + 1); a = substr(a, 1, at - 1) } else { pa = "" }
		at = index(b, "-"); if (at) { pb = substr(b, at + 1); b = substr(b, 1, at - 1) } else { pb = "" }
		split(a, ca, "."); split(b, cb, ".")
		for (i = 1; i <= 3; i++) { c = cmpnum(ca[i], cb[i]); if (c != 0) return c }
		if (pa == "" || pb == "") return pa == pb ? 0 : (pa == "" ? 1 : -1)
		n = split(pa, x, "."); m = split(pb, y, ".")
		for (i = 1; i <= n && i <= m; i++) { c = ident(x[i], y[i]); if (c != 0) return c }
		return cmpnum(n, m)
	}
	NR == 1 || compare($0, best) > 0 { best = $0 }
	END { print best }
	'
)

case $version in
*-*)
	if [ "$highest" = "$version" ]; then
		echo latest
	fi
	exit 0
	;;
esac

# Compare numerically per component, since 0.10 is higher than 0.9.
{
	for tag in $tags; do
		printf '%s\n' "$tag"
	done
	printf 'v%s\n' "$version"
} | awk -v ver="$version" '
	BEGIN {
		split(ver, v, ".")
		vm = v[1] + 0; vn = v[2] + 0; vp = v[3] + 0
		minor_best = 1; major_best = 1
	}
	/^v[0-9]+\.[0-9]+\.[0-9]+$/ {
		t = substr($0, 2)
		split(t, c, ".")
		m = c[1] + 0; n = c[2] + 0; p = c[3] + 0
		higher = (m > vm) || (m == vm && n > vn) || (m == vm && n == vn && p > vp)
		if (higher) {
			if (m == vm) major_best = 0
			if (m == vm && n == vn) minor_best = 0
		}
	}
	END {
		if (minor_best) print vm "." vn
		if (major_best) print vm
	}
'

if [ "$highest" = "$version" ]; then
	echo latest
fi
