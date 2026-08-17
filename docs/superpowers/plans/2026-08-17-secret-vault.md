# Secret Vault Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `vault`, a bash CLI that stores per-entry age-encrypted secrets + agent instructions behind Secure Enclave Touch ID, plus a `secret-vault` agent skill that teaches AI agents to request secrets through it.

**Architecture:** Single bash script wrapping `age` + `age-plugin-se`. One `.age` file per entry under `$VAULT_DIR/entries/`, a plaintext TSV `index` for discovery, decryption to stdout only (Touch ID prompt per `get`). Plain-shell test harness (`tests/run.sh`) using a non-Secure-Enclave `age-keygen` identity via `VAULT_TEST_IDENTITY`/`VAULT_TEST_RECIPIENT` env overrides, so tests never require Touch ID.

**Tech Stack:** bash (macOS `/bin/bash` 3.2 compatible — no `local -a` arrays, no `mapfile`), age >= 1.3.0, age-plugin-se.

**Spec:** `docs/superpowers/specs/2026-08-17-secret-vault-design.md`

## Global Constraints

- bash 3.2 compatible (macOS ships 3.2): no associative arrays, no `mapfile`, no `local -n`.
- Entry names match `^[a-z0-9][a-z0-9-]*$` (function `valid_name`).
- Plaintext secrets NEVER persist to disk except inside `mktemp` files (mode 600) during add/edit, which are `rm -P`'d immediately after encryption.
- All error messages go to stderr prefixed `vault: `, via `die() { echo "vault: $*" >&2; exit 1; }`; failures exit non-zero.
- Env overrides: `VAULT_DIR` (default `$HOME/.vault`), `VAULT_TEST_IDENTITY`, `VAULT_TEST_RECIPIENT` (test only — bypass Secure Enclave keygen/lookup).
- Dependencies: `age`, `age-plugin-se` (checked in `cmd_init`), `age-keygen` (tests only).

---

### Task 1: Script skeleton + test harness

**Files:**
- Create: `vault`
- Create: `tests/run.sh`

**Interfaces:**
- Produces: `vault` executable; `die()`, `usage()`, dispatch `case`; test harness functions `setup`, `teardown`, `check`, `ok`, `bad` used by all later test steps.

- [ ] **Step 1: Write the failing test**

Create `tests/run.sh`:

```bash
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

# --- summary ---
echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
```

- [ ] **Step 2: Run test to verify it fails**

Run: `chmod +x tests/run.sh && tests/run.sh`
Expected: FAIL — `"$VAULT": No such file or directory`, rc reported as 127 not 1.

- [ ] **Step 3: Write minimal implementation**

Create `vault`:

```bash
#!/usr/bin/env bash
set -euo pipefail

VAULT_DIR="${VAULT_DIR:-$HOME/.vault}"
ENTRIES_DIR="$VAULT_DIR/entries"
INDEX="$VAULT_DIR/index"
IDENTITY="${VAULT_TEST_IDENTITY:-$VAULT_DIR/identity.txt}"
RECIPIENT_FILE="$VAULT_DIR/recipient"
BACKUP_RECIPIENT_FILE="$VAULT_DIR/recipient-backup"

die() { echo "vault: $*" >&2; exit 1; }

usage() {
  cat >&2 <<'EOF'
usage: vault <command> [args]

commands:
  init [--force]   create vault, generate Secure Enclave key
  list             list entries (name + description)
  get <name>       decrypt entry to stdout (Touch ID)
  add <name>       create entry in $EDITOR
  edit <name>      edit entry in $EDITOR
  remove <name>    delete entry
EOF
  exit 1
}

case "${1:-}" in
  init)   shift; cmd_init "$@" ;;
  list)   cmd_list ;;
  get)    shift; cmd_get "$@" ;;
  add)    shift; cmd_add "$@" ;;
  edit)   shift; cmd_edit "$@" ;;
  remove) shift; cmd_remove "$@" ;;
  *)      usage ;;
esac
```

(The `cmd_*` functions do not exist yet — the `*)` branch handles the no-args test. Later tasks insert each function ABOVE the `case` block.)

- [ ] **Step 4: Run test to verify it passes**

Run: `chmod +x vault && tests/run.sh`
Expected: `2 passed, 0 failed`

- [ ] **Step 5: Commit**

```bash
git init 2>/dev/null; git add vault tests/run.sh
git commit -m "feat: vault script skeleton and test harness"
```

---

### Task 2: `vault init`

**Files:**
- Modify: `vault` (insert `cmd_init` above the `case` block)
- Modify: `tests/run.sh` (append tests before the summary block)

**Interfaces:**
- Produces: `cmd_init [--force]`. In test mode (`VAULT_TEST_IDENTITY` set) it only ensures directories/index exist — tests never touch age-plugin-se. Real mode: dependency checks → `age-plugin-se keygen --access-control=any-biometry` → writes `identity.txt` (chmod 600) and `recipient`.

- [ ] **Step 1: Write the failing test**

Append to `tests/run.sh` (before summary):

```bash
setup
"$VAULT" init
check "init creates entries dir" "0" "$([ -d "$VAULT_DIR/entries" ]; echo $?)"
check "init creates index" "0" "$([ -f "$VAULT_DIR/index" ]; echo $?)"
teardown
```

Note: with `VAULT_TEST_IDENTITY` exported by `setup`, `init` must succeed without age-plugin-se.

- [ ] **Step 2: Run test to verify it fails**

Run: `tests/run.sh`
Expected: FAIL — `vault: cmd_init: command not found` (or rc 127 from the `init` call).

- [ ] **Step 3: Write minimal implementation**

Insert above the `case` block in `vault`:

```bash
cmd_init() {
  mkdir -p "$ENTRIES_DIR"
  touch "$INDEX"
  if [ -n "${VAULT_TEST_IDENTITY:-}" ]; then
    return 0  # test mode: identity/recipient provided via env
  fi
  command -v age >/dev/null          || die "age not found — brew install age"
  command -v age-plugin-se >/dev/null || die "age-plugin-se not found — brew install age-plugin-se"
  if [ -f "$VAULT_DIR/identity.txt" ] && [ "${1:-}" != "--force" ]; then
    die "identity already exists — use --force to regenerate"
  fi
  age-plugin-se keygen --access-control=any-biometry -o "$VAULT_DIR/identity.txt"
  chmod 600 "$VAULT_DIR/identity.txt"
  age-plugin-se recipients -i "$VAULT_DIR/identity.txt" | grep '^age1' > "$RECIPIENT_FILE"
  echo "vault initialized at $VAULT_DIR" >&2
  echo "tip: create a backup recipient (see README) so a dead Mac doesn't lose your secrets" >&2
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `tests/run.sh`
Expected: `4 passed, 0 failed`

- [ ] **Step 5: Commit**

```bash
git add vault tests/run.sh
git commit -m "feat: vault init"
```

---

### Task 3: `vault list`

**Files:**
- Modify: `vault` (insert `cmd_list`)
- Modify: `tests/run.sh`

**Interfaces:**
- Produces: `cmd_list` — prints TSV index to stdout via `cat`; empty/missing index prints a hint to stderr, exit 0.

- [ ] **Step 1: Write the failing test**

```bash
setup
out=$("$VAULT" list 2>&1); rc=$?
check "empty list exits 0" "0" "$rc"
case "$out" in *"no entries"*) ok "empty list hints" ;; *) bad "empty list hints"; echo "  got: $out" ;; esac
printf 'foo\ttest entry\n' > "$VAULT_DIR/index"
out=$("$VAULT" list)
check "list prints index" "foo	test entry" "$out"
teardown
```

- [ ] **Step 2: Run test to verify it fails**

Run: `tests/run.sh` — Expected: FAIL (`cmd_list: command not found`).

- [ ] **Step 3: Write minimal implementation**

```bash
cmd_list() {
  if [ ! -s "$INDEX" ]; then
    echo "vault: no entries yet — vault add <name>" >&2
    return 0
  fi
  cat "$INDEX"
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `tests/run.sh` — Expected: `7 passed, 0 failed`

- [ ] **Step 5: Commit**

```bash
git add vault tests/run.sh
git commit -m "feat: vault list"
```

---

### Task 4: `vault get` (with `--code NNNN` session confirmation)

**Files:**
- Modify: `vault` (insert `require_identity`, `valid_name`, `confirm_request`, `cmd_get`)
- Modify: `tests/run.sh`

**Interfaces:**
- Produces: `require_identity` (dies if `$IDENTITY` missing), `valid_name <name>` (regex `^[a-z0-9][a-z0-9-]*$`), `confirm_request <code> <name>` (osascript OK/Cancel dialog, skipped in test mode), `cmd_get [--code NNNN] <name>` — decrypts to stdout via `age -d -i "$IDENTITY"`. `require_identity`/`valid_name` are reused by add/edit/remove.
- Design note (spec): the Touch ID prompt from age-plugin-se is NOT customizable; the session code lives in a vault-owned dialog shown before decrypt.

- [ ] **Step 1: Write the failing test**

```bash
setup
printf 'top-secret\n' | age -r "$VAULT_TEST_RECIPIENT" -o "$VAULT_DIR/entries/api.age"
printf 'api\ttest api key\n' > "$VAULT_DIR/index"
out=$("$VAULT" get api)
check "get decrypts to stdout" "top-secret" "$out"
out=$("$VAULT" get --code 1234 api)
check "get with valid code decrypts" "top-secret" "$out"
"$VAULT" get --code 12 api 2>/dev/null; check "malformed code rejected" "1" "$?"
"$VAULT" get --code abcd api 2>/dev/null; check "non-numeric code rejected" "1" "$?"
"$VAULT" get nope 2>/dev/null; check "missing entry exits non-zero" "1" "$?"
"$VAULT" get 'BAD NAME' 2>/dev/null; check "invalid name exits non-zero" "1" "$?"
teardown

setup
age-keygen -o "$TEST_DIR/other-key.txt" 2>/dev/null
printf 'secret\n' | age -r "$VAULT_TEST_RECIPIENT" -o "$VAULT_DIR/entries/api.age"
VAULT_TEST_IDENTITY="$TEST_DIR/other-key.txt" "$VAULT" get api 2>/dev/null
check "wrong identity exits non-zero" "1" "$?"
teardown
```

(The wrong-identity case simulates a declined/failed decrypt without Touch ID. Dialog is skipped in test mode, keeping the suite headless.)

- [ ] **Step 2: Run test to verify it fails**

Run: `tests/run.sh` — Expected: FAIL (`cmd_get: command not found`).

- [ ] **Step 3: Write minimal implementation**

```bash
require_identity() {
  [ -f "$IDENTITY" ] || die "identity not found — run vault init"
}

valid_name() { [[ "${1:-}" =~ ^[a-z0-9][a-z0-9-]*$ ]]; }

confirm_request() { # <code> <name>
  # Skipped in test mode so the suite stays headless.
  [ -n "${VAULT_TEST_IDENTITY:-}" ] && return 0
  osascript - "$1" "$2" <<'EOF' >/dev/null 2>&1 || die "request cancelled by user"
on run argv
  set theCode to item 1 of argv
  set theName to item 2 of argv
  display dialog "Session code " & theCode & " requests entry '" & theName & "'." & return & return & "Continue to Touch ID only if this matches what your agent announced." with title "vault secret request" buttons {"Cancel", "Continue"} default button "Continue" cancel button "Cancel" with icon caution
end run
EOF
}

cmd_get() {
  require_identity
  local code=""
  if [ "${1:-}" = "--code" ]; then
    code="${2:-}"
    [[ "$code" =~ ^[0-9]{4}$ ]] || die "invalid code — expected 4 digits (--code NNNN)"
    shift 2
  fi
  local name="${1:-}"
  valid_name "$name" || die "invalid name — use lowercase letters, digits, dashes"
  local f="$ENTRIES_DIR/$name.age"
  if [ ! -f "$f" ]; then
    echo "vault: no entry '$name'" >&2
    if [ -s "$INDEX" ]; then echo "available:" >&2; cut -f1 "$INDEX" >&2; fi
    exit 1
  fi
  [ -n "$code" ] && confirm_request "$code" "$name"
  age -d -i "$IDENTITY" "$f" || die "decryption declined or failed"
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `tests/run.sh` — Expected: `13 passed, 0 failed`

- [ ] **Step 5: Commit**

```bash
git add vault tests/run.sh
git commit -m "feat: vault get with session-code confirmation"
```

---

### Task 5: `vault add`

**Files:**
- Modify: `vault` (insert `index_set`, `index_del`, `recipients`, `encrypt_entry`, `cmd_add`)
- Modify: `tests/run.sh`

**Interfaces:**
- Produces: `index_set <name> <desc>` (append or replace TSV line), `index_del <name>`, `recipients` (prints recipient keys, one per line: test override, else `recipient` + optional `recipient-backup`), `encrypt_entry <out>` (stdin → age-encrypted file to all recipients), `cmd_add <name>`.
- Test hook: `$EDITOR` is honored; tests point it at a fake-editor script.

- [ ] **Step 1: Write the failing test**

```bash
setup
cat > "$TEST_DIR/editor.sh" <<'EOF'
#!/usr/bin/env bash
printf '# api\n\n## Credentials\n- API_KEY=abc123\n' > "$1"
EOF
chmod +x "$TEST_DIR/editor.sh"
printf 'test api key\n' | EDITOR="$TEST_DIR/editor.sh" "$VAULT" add api >/dev/null 2>&1
check "add exits 0" "0" "$?"
check "add writes entry file" "0" "$([ -f "$VAULT_DIR/entries/api.age" ]; echo $?)"
check "add updates index" "api	test api key" "$(cat "$VAULT_DIR/index")"
out=$("$VAULT" get api)
case "$out" in *API_KEY=abc123*) ok "add/get round-trip" ;; *) bad "add/get round-trip"; echo "  got: $out" ;; esac
check "temp file cleaned" "0" "$(ls "${TMPDIR:-/tmp}"/vault.* 2>/dev/null | wc -l | tr -d ' ')"

# unchanged editor -> abort
cat > "$TEST_DIR/noop-editor.sh" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
chmod +x "$TEST_DIR/noop-editor.sh"
printf 'x\n' | EDITOR="$TEST_DIR/noop-editor.sh" "$VAULT" add unchanged 2>/dev/null
check "unchanged add aborts" "1" "$?"
check "aborted add leaves no file" "1" "$([ -f "$VAULT_DIR/entries/unchanged.age" ]; echo $?)"

# duplicate rejection
printf 'x\n' | EDITOR="$TEST_DIR/editor.sh" "$VAULT" add api 2>/dev/null
check "duplicate add rejected" "1" "$?"
teardown
```

- [ ] **Step 2: Run test to verify it fails**

Run: `tests/run.sh` — Expected: FAIL (`cmd_add: command not found`).

- [ ] **Step 3: Write minimal implementation**

```bash
index_set() { # <name> <desc>
  local name="$1" desc="$2"
  touch "$INDEX"
  if grep -qF "$name	" "$INDEX"; then
    awk -v n="$name" -v d="$desc" 'BEGIN{FS=OFS="\t"} $1==n{$2=d} {print}' "$INDEX" > "$INDEX.tmp"
    mv "$INDEX.tmp" "$INDEX"
  else
    printf '%s\t%s\n' "$name" "$desc" >> "$INDEX"
  fi
}

index_del() { # <name>
  [ -f "$INDEX" ] || return 0
  awk -v n="$1" 'BEGIN{FS=OFS="\t"} $1!=n' "$INDEX" > "$INDEX.tmp"
  mv "$INDEX.tmp" "$INDEX"
}

recipients() {
  if [ -n "${VAULT_TEST_RECIPIENT:-}" ]; then
    printf '%s\n' "$VAULT_TEST_RECIPIENT"
    return
  fi
  [ -f "$RECIPIENT_FILE" ] && cat "$RECIPIENT_FILE"
  [ -f "$BACKUP_RECIPIENT_FILE" ] && cat "$BACKUP_RECIPIENT_FILE"
}

encrypt_entry() { # stdin -> file $1
  local out="$1" args=() r
  while IFS= read -r r; do [ -n "$r" ] && args+=(-r "$r"); done < <(recipients)
  [ "${#args[@]}" -gt 0 ] || die "no recipients — run vault init"
  age "${args[@]}" -o "$out"
}

cmd_add() {
  require_identity
  local name="${1:-}"
  valid_name "$name" || die "invalid name — use lowercase letters, digits, dashes"
  [ -f "$ENTRIES_DIR/$name.age" ] && die "entry '$name' already exists"
  printf 'description (one line): ' >&2
  read -r desc
  [ -n "$desc" ] || die "description required"
  local tmp before
  tmp=$(mktemp "${TMPDIR:-/tmp}/vault.XXXXXX")
  chmod 600 "$tmp"
  cat > "$tmp" <<EOF
# $name

## Credentials
- KEY=value

## Agent instructions

EOF
  before=$(shasum "$tmp")
  "${EDITOR:-vi}" "$tmp"
  if [ "$(shasum "$tmp")" = "$before" ]; then
    rm -P "$tmp"
    die "unchanged — aborted"
  fi
  encrypt_entry "$ENTRIES_DIR/$name.age" < "$tmp"
  rm -P "$tmp"
  index_set "$name" "$desc"
  echo "vault: added '$name'" >&2
}
```

Note: `local args=()` + `"${args[@]}"` is bash-3.2-safe here because `args` is never empty when used (guarded by the `die`).

- [ ] **Step 4: Run test to verify it passes**

Run: `tests/run.sh` — Expected: `21 passed, 0 failed`

- [ ] **Step 5: Commit**

```bash
git add vault tests/run.sh
git commit -m "feat: vault add with index and encryption helpers"
```

---

### Task 6: `vault edit`

**Files:**
- Modify: `vault` (insert `cmd_edit`)
- Modify: `tests/run.sh`

**Interfaces:**
- Consumes: `require_identity`, `valid_name`, `encrypt_entry`, `index_set` (Task 5).
- Produces: `cmd_edit <name>` — decrypt → `$EDITOR` → atomic re-encrypt (`$f.tmp` + `mv`) → optional description update.

- [ ] **Step 1: Write the failing test**

```bash
setup
printf '# api\n\n## Credentials\n- API_KEY=abc123\n' | age -r "$VAULT_TEST_RECIPIENT" -o "$VAULT_DIR/entries/api.age"
printf 'api\told desc\n' > "$VAULT_DIR/index"
cat > "$TEST_DIR/editor.sh" <<'EOF'
#!/usr/bin/env bash
printf '# api\n\n## Credentials\n- API_KEY=rotated456\n' > "$1"
EOF
chmod +x "$TEST_DIR/editor.sh"
printf 'new desc\n' | EDITOR="$TEST_DIR/editor.sh" "$VAULT" edit api >/dev/null 2>&1
check "edit exits 0" "0" "$?"
out=$("$VAULT" get api)
case "$out" in *rotated456*) ok "edit re-encrypts new content" ;; *) bad "edit re-encrypts new content"; echo "  got: $out" ;; esac
check "edit updates description" "api	new desc" "$(cat "$VAULT_DIR/index")"
check "edit cleans temp file" "0" "$(ls "${TMPDIR:-/tmp}"/vault.* 2>/dev/null | wc -l | tr -d ' ')"
"$VAULT" edit ghost 2>/dev/null; check "edit missing entry exits non-zero" "1" "$?"
teardown
```

- [ ] **Step 2: Run test to verify it fails**

Run: `tests/run.sh` — Expected: FAIL (`cmd_edit: command not found`).

- [ ] **Step 3: Write minimal implementation**

```bash
cmd_edit() {
  require_identity
  local name="${1:-}"
  valid_name "$name" || die "invalid name — use lowercase letters, digits, dashes"
  local f="$ENTRIES_DIR/$name.age"
  [ -f "$f" ] || die "no entry '$name'"
  local tmp
  tmp=$(mktemp "${TMPDIR:-/tmp}/vault.XXXXXX")
  chmod 600 "$tmp"
  if ! age -d -i "$IDENTITY" -o "$tmp" "$f"; then
    rm -P "$tmp"
    die "decryption declined or failed"
  fi
  "${EDITOR:-vi}" "$tmp"
  encrypt_entry "$f.tmp" < "$tmp"
  mv "$f.tmp" "$f"
  rm -P "$tmp"
  printf 'new description (empty = keep current): ' >&2
  read -r desc
  [ -n "$desc" ] && index_set "$name" "$desc"
  echo "vault: updated '$name'" >&2
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `tests/run.sh` — Expected: `26 passed, 0 failed`

- [ ] **Step 5: Commit**

```bash
git add vault tests/run.sh
git commit -m "feat: vault edit"
```

---

### Task 7: `vault remove`

**Files:**
- Modify: `vault` (insert `cmd_remove`)
- Modify: `tests/run.sh`

**Interfaces:**
- Consumes: `valid_name`, `index_del`.
- Produces: `cmd_remove <name>` — interactive `[y/N]` confirm, deletes entry file + index line.

- [ ] **Step 1: Write the failing test**

```bash
setup
printf 'x\n' | age -r "$VAULT_TEST_RECIPIENT" -o "$VAULT_DIR/entries/api.age"
printf 'api\ttest api key\n' > "$VAULT_DIR/index"
printf 'n\n' | "$VAULT" remove api 2>/dev/null
check "remove declines on 'n'" "1" "$?"
check "declined remove keeps file" "0" "$([ -f "$VAULT_DIR/entries/api.age" ]; echo $?)"
printf 'y\n' | "$VAULT" remove api >/dev/null 2>&1
check "remove exits 0 on 'y'" "0" "$?"
check "remove deletes file" "1" "$([ -f "$VAULT_DIR/entries/api.age" ]; echo $?)"
check "remove clears index" "" "$(cat "$VAULT_DIR/index")"
teardown
```

- [ ] **Step 2: Run test to verify it fails**

Run: `tests/run.sh` — Expected: FAIL (`cmd_remove: command not found`).

- [ ] **Step 3: Write minimal implementation**

```bash
cmd_remove() {
  local name="${1:-}"
  valid_name "$name" || die "invalid name — use lowercase letters, digits, dashes"
  local f="$ENTRIES_DIR/$name.age"
  [ -f "$f" ] || die "no entry '$name'"
  printf "vault: remove '%s'? [y/N] " "$name" >&2
  read -r confirm
  [ "$confirm" = "y" ] || die "aborted"
  rm -f "$f"
  index_del "$name"
  echo "vault: removed '$name'" >&2
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `tests/run.sh` — Expected: `31 passed, 0 failed`

- [ ] **Step 5: Commit**

```bash
git add vault tests/run.sh
git commit -m "feat: vault remove"
```

---

### Task 8: Agent skill `secret-vault`

**Files:**
- Create: `skill/secret-vault/SKILL.md`

**Interfaces:**
- Produces: user-scope skill content. Installation target (manual step in README): copy `skill/secret-vault/` to `~/.agents/skills/secret-vault/`.

- [ ] **Step 1: Write the failing test**

Append to `tests/run.sh`:

```bash
check "SKILL.md exists" "0" "$([ -f skill/secret-vault/SKILL.md ]; echo $?)"
head -5 skill/secret-vault/SKILL.md | grep -q '^name: secret-vault'
check "SKILL.md has name frontmatter" "0" "$?"
head -5 skill/secret-vault/SKILL.md | grep -q '^description:.*credential'
check "SKILL.md has trigger description" "0" "$?"
```

- [ ] **Step 2: Run test to verify it fails**

Run: `tests/run.sh` — Expected: FAIL (`SKILL.md exists`).

- [ ] **Step 3: Write minimal implementation**

Create `skill/secret-vault/SKILL.md`:

```markdown
---
name: secret-vault
description: Use when you need an API key, password, credential, or usage instructions for an external service. Retrieves secrets from the user's Touch ID-gated `vault` CLI — never ask the user to paste secrets.
---

# Secret Vault

The user stores credentials and per-service instructions in `vault`, a CLI where
every decryption is approved by the human via Touch ID. The human is the gate.

## Rules

1. Run `vault list` to see available entries (name + one-line description).
2. If an entry matches your need, generate a random 4-digit session code, tell
   the user WHY you need the secret together with the code ("requesting
   `betterstack`, session code 1234"), then run `vault get --code <code>
   <name>`. The human compares the announced code and entry name against the
   vault dialog, then approves via Touch ID — they are the gate.
3. Follow the entry's "Agent instructions" section — it may contain
   service-specific caveats and commands.
4. Use credentials via environment variables scoped to the single command that
   needs them. NEVER write secrets into files, commits, logs, or repeat them in
   chat beyond what the task requires.
5. If no entry matches, ask the human to run `vault add <name>` — do not ask
   them to paste the secret into chat.
6. Writes are human-only: NEVER run `vault add`, `vault edit`, or
   `vault remove`. If a secret is missing or wrong, ask the human to fix it.
7. If `vault get` fails or the Touch ID prompt is declined, do NOT retry in a
   loop — stop and ask the human.
8. Never read `~/.vault/identity.txt` or decrypt `.age` files with anything
   other than `vault get`.
```

- [ ] **Step 4: Run test to verify it passes**

Run: `tests/run.sh` — Expected: `34 passed, 0 failed`

- [ ] **Step 5: Commit**

```bash
git add skill/secret-vault/SKILL.md tests/run.sh
git commit -m "feat: secret-vault agent skill"
```

---

### Task 9: README + manual smoke test

**Files:**
- Create: `README.md`

**Interfaces:**
- Consumes: all commands. Produces: install/usage/backup docs; smoke-test checklist.

- [ ] **Step 1: Write README**

Create `README.md`:

```markdown
# secret-vault

Per-entry encrypted secrets for you and your AI agents, gated by Touch ID
(Secure Enclave) via [age](https://age-encryption.org) +
[age-plugin-se](https://github.com/remko/age-plugin-se).

Each entry bundles credentials with agent-facing instructions. Decryption of
an entry always requires biometric confirmation — an AI agent can request a
secret, but only you can release it.

## Install

```sh
brew install age age-plugin-se
ln -s "$PWD/vault" ~/.local/bin/vault   # or anywhere on PATH
vault init
```

To teach Kimi Code agents about the vault:

```sh
mkdir -p ~/.agents/skills
cp -r skill/secret-vault ~/.agents/skills/
```

## Usage

- `vault list` — show entries (name + description), no Touch ID
- `vault add <name>` — create entry in $EDITOR (credentials + instructions)
- `vault get [--code NNNN] <name>` — decrypt entry to stdout (Touch ID prompt).
  With `--code`, a dialog shows the session code and entry name first — an AI
  agent announces the code in its session so you can verify who is asking.
- `vault edit <name>` — edit entry in $EDITOR
- `vault remove <name>` — delete entry (asks confirmation)

Set `VAULT_DIR` to use a non-default location (default `~/.vault`).

## Backup (recommended)

The Secure Enclave key cannot leave this Mac. Add a passphrase-protected
backup recipient so a dead Mac doesn't lose your secrets:

```sh
age-keygen | age -p > ~/.vault/identity-backup.txt.age   # keep the printed public key:
age-keygen -y <(age -d ~/.vault/identity-backup.txt.age) # or copy it from keygen output
echo 'age1...backup public key...' > ~/.vault/recipient-backup
```

While `recipient-backup` exists, every new/edited entry encrypts to BOTH keys.
Re-add existing entries with `vault edit` to cover them.

## Tests

`tests/run.sh` — runs fully without Touch ID using a test age key.
```

- [ ] **Step 2: Manual smoke test (human, requires Touch ID Mac)**

```bash
brew install age age-plugin-se
./vault init                                   # generates Secure Enclave key
printf 'smoke test\n' | ./vault add smoke      # $EDITOR: write a fake credential, save
./vault list
./vault get smoke                              # expect Touch ID prompt, content on stdout
./vault get --code 1234 smoke                  # expect dialog showing code 1234 + entry name, then Touch ID
printf 'y\n' | ./vault remove smoke
```

Expected: each step behaves as documented; `get` shows the Touch ID prompt.

- [ ] **Step 3: Commit**

```bash
git add README.md
git commit -m "docs: README with install, usage, backup"
```

---

## Self-Review Notes

- Spec coverage: init/list/get/add/edit/remove ✓ (Tasks 2–7), index ✓ (Task 5), per-entry encryption ✓, stdout-only get ✓ (Task 4), temp-file hygiene ✓ (Tasks 5–6 tests), backup recipient ✓ (recipients() Task 5 + README Task 9), agent skill rules 1–8 ✓ (Task 8), test suite without Touch ID ✓ (harness Task 1). Human-only CRUD ✓ (skill rule 6).
- Deviation from spec: tests use a plain `age-keygen` identity instead of passphrase-protected — simpler, exercises identical code paths via the same env overrides.
- `recipients()`, `index_set`, `index_del`, `encrypt_entry`, `require_identity`, `valid_name` names are consistent across tasks.
