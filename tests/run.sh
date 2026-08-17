#!/usr/bin/env bash
set -uo pipefail
cd "$(dirname "$0")/.."
VAULT="$PWD/vault"
pass=0; fail=0; TEST_DIR=""

setup() {
  TEST_DIR=$(mktemp -d)
  export VAULT_DIR="$TEST_DIR/vault"
  age-keygen -o "$TEST_DIR/key.txt" 2>/dev/null
  export VAULT_TEST_IDENTITY="$TEST_DIR/key.txt"
  export VAULT_TEST_RECIPIENT="$(age-keygen -y "$TEST_DIR/key.txt")"
  mkdir -p "$VAULT_DIR/entries"
  : > "$VAULT_DIR/index"
}

teardown() { rm -rf "$TEST_DIR"; }

ok()  { pass=$((pass+1)); echo "ok   - $1"; }
bad() { fail=$((fail+1)); echo "FAIL - $1"; }

# check <name> <expected> <actual>
check() {
  if [ "$2" = "$3" ]; then ok "$1"; else
    bad "$1"; echo "  expected: [$2]"; echo "  actual:   [$3]"
  fi
}

# --- tests ---

setup
out=$("$VAULT" 2>&1); rc=$?
check "no args exits non-zero" "1" "$rc"
case "$out" in *usage:*) ok "no args prints usage" ;; *) bad "no args prints usage"; echo "  got: $out" ;; esac
teardown

setup
"$VAULT" init
check "init creates entries dir" "0" "$([ -d "$VAULT_DIR/entries" ]; echo $?)"
check "init creates index" "0" "$([ -f "$VAULT_DIR/index" ]; echo $?)"
teardown

# --- summary ---
echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
