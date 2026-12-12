#!/bin/sh
# Tests scripts/check-versions.sh. Run from the repository root.
set -u
# shellcheck source=scripts/test/lib.sh
. "$(dirname "$0")/lib.sh"

script=$PWD/scripts/check-versions.sh
assert_executable "check-versions.sh exists and is executable" "$script"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
manifest=$tmp/module.yaml
package=$tmp/package.json
driver=$tmp/driver.yaml

run() {
	MODULE_YAML=$manifest PACKAGE_JSON=$package DRIVER_YAML=$driver "$script"
}

printf 'name: machines\nversion: 0.2.0-rc.1\n' >"$manifest"
printf '{"version":"0.2.0-rc.1"}\n' >"$package"
out=$(run 2>&1) || fail "matching files pass: $out"
assert_contains "it prints the version" "$out" "version=0.2.0-rc.1"

printf '{"version":"0.2.0"}\n' >"$package"
assert_fails "a page package that differs fails" run
assert_contains "the message names both files" "$FAILED_OUTPUT" "package.json"

printf '{"name":"page"}\n' >"$package"
assert_fails "a page package with no version fails" run

printf 'name: machines\n' >"$manifest"
printf '{"version":"0.2.0"}\n' >"$package"
assert_fails "a manifest with no version fails" run

printf 'name: machines\nversion: 0.2.0\n' >"$manifest"
printf 'name: moonraker\nkind: driver\nversion: 0.1.3\n' >"$driver"
out=$(run 2>&1) || fail "a driver module at its own MAJOR.MINOR.PATCH passes: $out"
pass "a driver module at its own MAJOR.MINOR.PATCH passes"

printf 'name: moonraker\nkind: driver\nversion: 0.2.0-rc.1\n' >"$driver"
assert_fails "a driver module with a prerelease version fails" run
assert_contains "the message names the driver manifest" "$FAILED_OUTPUT" "driver.yaml"

printf 'name: moonraker\nkind: driver\nversion: 0.01.0\n' >"$driver"
assert_fails "a zero-padded driver module version fails" run

rm "$driver"
rm "$package"
assert_fails "a missing page package fails" run

echo "all check-versions assertions passed"
