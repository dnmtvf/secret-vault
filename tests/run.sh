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
  export VAULT_TEST_NO_NOTIFY=1
  "$VAULT" init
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
check "init creates entries dir" "0" "$([ -d "$VAULT_DIR/entries" ]; echo $?)"
check "init creates index" "0" "$([ -f "$VAULT_DIR/index" ]; echo $?)"
teardown

setup
out=$("$VAULT" 2>&1); rc=$?
check "no args exits non-zero" "1" "$rc"
case "$out" in *usage:*) ok "no args prints usage" ;; *) bad "no args prints usage"; echo "  got: $out" ;; esac
teardown

setup
out=$("$VAULT" list 2>&1); rc=$?
check "empty list exits 0" "0" "$rc"
case "$out" in *"no entries"*) ok "empty list hints" ;; *) bad "empty list hints"; echo "  got: $out" ;; esac
printf 'foo\ttest entry\n' > "$VAULT_DIR/index"
out=$("$VAULT" list)
check "list prints index" "foo	test entry" "$out"
teardown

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

setup
cat > "$TEST_DIR/fail-editor.sh" <<'EOF'
#!/usr/bin/env bash
echo "secret content" > "$1"
exit 1
EOF
chmod +x "$TEST_DIR/fail-editor.sh"
printf 'desc\n' | EDITOR="$TEST_DIR/fail-editor.sh" "$VAULT" add leaktest 2>/dev/null
check "failing editor aborts add" "1" "$?"
check "no plaintext temp leaked" "0" "$(ls "${TMPDIR:-/tmp}"/vault.* 2>/dev/null | wc -l | tr -d ' ')"
teardown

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

# index_set suffix-name regression: adding "key" after "api-key" must not
# be swallowed by the substring grep.
setup
cat > "$TEST_DIR/editor.sh" <<'EOF'
#!/usr/bin/env bash
printf 'content-%s\n' "$(basename "$1")" > "$1"
EOF
chmod +x "$TEST_DIR/editor.sh"
printf 'api key desc\n' | EDITOR="$TEST_DIR/editor.sh" "$VAULT" add api-key >/dev/null 2>&1
check "add api-key exits 0" "0" "$?"
printf 'key desc\n' | EDITOR="$TEST_DIR/editor.sh" "$VAULT" add key >/dev/null 2>&1
check "add key exits 0" "0" "$?"
check "index has both api-key and key" "api-key	api key desc
key	key desc" "$(cat "$VAULT_DIR/index")"
out=$("$VAULT" list)
case "$out" in *api-key*key*) ok "list shows both names" ;; *) bad "list shows both names"; echo "  got: $out" ;; esac
teardown

# cmd_edit with EOF on stdin must still exit 0 after a successful edit.
setup
printf '# api\n\n## Credentials\n- API_KEY=abc123\n' | age -r "$VAULT_TEST_RECIPIENT" -o "$VAULT_DIR/entries/api.age"
printf 'api\told desc\n' > "$VAULT_DIR/index"
cat > "$TEST_DIR/editor.sh" <<'EOF'
#!/usr/bin/env bash
printf '# api\n\n## Credentials\n- API_KEY=eof789\n' > "$1"
EOF
chmod +x "$TEST_DIR/editor.sh"
EDITOR="$TEST_DIR/editor.sh" "$VAULT" edit api >/dev/null 2>&1 < /dev/null
check "edit with EOF stdin exits 0" "0" "$?"
out=$("$VAULT" get api)
case "$out" in *eof789*) ok "EOF edit re-encrypted new content" ;; *) bad "EOF edit re-encrypted new content"; echo "  got: $out" ;; esac
teardown

# real-mode recipients(): entry must decrypt with BOTH main and backup keys.
setup
age-keygen -o "$TEST_DIR/key2.txt" 2>/dev/null
age-keygen -y "$TEST_DIR/key2.txt" > "$VAULT_DIR/recipient-backup"
cat "$VAULT_DIR/recipient" 2>/dev/null || true
printf '%s\n' "$VAULT_TEST_RECIPIENT" > "$VAULT_DIR/recipient"
cat > "$TEST_DIR/editor.sh" <<'EOF'
#!/usr/bin/env bash
printf 'dual-secret\n' > "$1"
EOF
chmod +x "$TEST_DIR/editor.sh"
printf 'dual desc\n' | env -u VAULT_TEST_RECIPIENT EDITOR="$TEST_DIR/editor.sh" "$VAULT" add dual >/dev/null 2>&1
check "real-mode add exits 0" "0" "$?"
out=$(age -d -i "$TEST_DIR/key.txt" "$VAULT_DIR/entries/dual.age")
check "entry decrypts with main identity" "dual-secret" "$out"
out=$(age -d -i "$TEST_DIR/key2.txt" "$VAULT_DIR/entries/dual.age")
check "entry decrypts with backup identity" "dual-secret" "$out"
teardown

check "SKILL.md exists" "0" "$([ -f skill/secret-vault/SKILL.md ]; echo $?)"
head -5 skill/secret-vault/SKILL.md | grep -q '^name: secret-vault'
check "SKILL.md has name frontmatter" "0" "$?"
head -5 skill/secret-vault/SKILL.md | grep -q '^description:.*credential'
check "SKILL.md has trigger description" "0" "$?"

# --- install-skills.sh ---

setup
HOME_DIR="$TEST_DIR/home"; mkdir -p "$HOME_DIR/.claude"
out=$(HOME="$HOME_DIR" ./install-skills.sh 2>&1)
check "installer exits 0" "0" "$?"
case "$out" in *"Restart or reload"*) ok "installer notes session reload" ;; *) bad "installer notes session reload"; echo "  got: $out" ;; esac
check "agents skill linked (always)" "0" "$([ -L "$HOME_DIR/.agents/skills/secret-vault" ]; echo $?)"
check "claude skill linked (dir exists)" "0" "$([ -L "$HOME_DIR/.claude/skills/secret-vault" ]; echo $?)"
check "codex skipped (no config dir)" "1" "$([ -e "$HOME_DIR/.codex/skills/secret-vault" ]; echo $?)"
HOME="$HOME_DIR" ./install-skills.sh >/dev/null 2>&1
check "rerun is idempotent" "0" "$?"
teardown

setup
HOME_DIR="$TEST_DIR/home"; mkdir -p "$HOME_DIR"
HOME="$HOME_DIR" ./install-skills.sh --agents-md "$TEST_DIR/AGENTS.md" >/dev/null 2>&1
grep -qF 'secret-vault:start' "$TEST_DIR/AGENTS.md"
check "agents-md snippet added" "0" "$?"
grep -qF 'vault get --code' "$TEST_DIR/AGENTS.md"
check "agents-md mentions code flow" "0" "$?"
lines_before=$(wc -l < "$TEST_DIR/AGENTS.md" | tr -d ' ')
HOME="$HOME_DIR" ./install-skills.sh --agents-md "$TEST_DIR/AGENTS.md" >/dev/null 2>&1
check "agents-md double-append guarded" "$lines_before" "$(wc -l < "$TEST_DIR/AGENTS.md" | tr -d ' ')"
teardown

# --- non-interactive write flags (TUI backend) ---

setup
printf '# api\n\n## Credentials\n- KEY=v1\n' > "$TEST_DIR/body.txt"
"$VAULT" add api --desc "flag add" --body-file "$TEST_DIR/body.txt" >/dev/null 2>&1
check "flag add exits 0" "0" "$?"
check "flag add updates index" "api	flag add" "$(cat "$VAULT_DIR/index")"
out=$("$VAULT" get api)
case "$out" in *KEY=v1*) ok "flag add round-trip" ;; *) bad "flag add round-trip"; echo "  got: $out" ;; esac
check "flag add no leftover temp" "0" "$(ls "${TMPDIR:-/tmp}"/vault.* 2>/dev/null | wc -l | tr -d ' ')"

printf 'x\n' > "$TEST_DIR/empty-ok.txt"; : > "$TEST_DIR/empty.txt"
"$VAULT" add nope --body-file "$TEST_DIR/body.txt" 2>/dev/null
check "add --body-file without --desc rejected" "1" "$?"
"$VAULT" add nope --desc x --body-file "$TEST_DIR/empty.txt" 2>/dev/null
check "add with empty body rejected" "1" "$?"
"$VAULT" add nope --desc x --bogus 2>/dev/null
check "unknown flag rejected" "1" "$?"

printf '# api\n\n## Credentials\n- KEY=v2\n' > "$TEST_DIR/body2.txt"
"$VAULT" edit api --body-file "$TEST_DIR/body2.txt" --desc "flag edit" </dev/null >/dev/null 2>&1
check "flag edit exits 0" "0" "$?"
out=$("$VAULT" get api)
case "$out" in *KEY=v2*) ok "flag edit round-trip" ;; *) bad "flag edit round-trip"; echo "  got: $out" ;; esac
check "flag edit updates desc" "api	flag edit" "$(cat "$VAULT_DIR/index")"
"$VAULT" edit api --body-file "$TEST_DIR/body2.txt" </dev/null >/dev/null 2>&1
check "flag edit without --desc keeps desc" "api	flag edit" "$(cat "$VAULT_DIR/index")"

# control characters in edit --desc must not corrupt the TSV index
"$VAULT" edit api --desc $'a\tb' --body-file "$TEST_DIR/body2.txt" </dev/null 2>/dev/null
check "tab in edit --desc rejected" "1" "$?"
check "edit desc unchanged after bad desc" "api	flag edit" "$(cat "$VAULT_DIR/index")"

# dangling flags must die with a clear message, not a bare bash error
out=$("$VAULT" add zz --desc 2>&1); rc=$?
check "dangling add --desc exits non-zero" "1" "$rc"
case "$out" in *"requires a value"*) ok "dangling add --desc message" ;; *) bad "dangling add --desc message"; echo "  got: $out" ;; esac
out=$("$VAULT" add zz --desc x --body-file 2>&1); rc=$?
check "dangling add --body-file exits non-zero" "1" "$rc"
case "$out" in *"requires a value"*) ok "dangling add --body-file message" ;; *) bad "dangling add --body-file message"; echo "  got: $out" ;; esac
out=$("$VAULT" edit api --desc 2>&1); rc=$?
check "dangling edit --desc exits non-zero" "1" "$rc"
case "$out" in *"requires a value"*) ok "dangling edit --desc message" ;; *) bad "dangling edit --desc message"; echo "  got: $out" ;; esac
teardown

# control characters in add --desc must not corrupt the TSV index
setup
printf '# api\n\n## Credentials\n- KEY=v1\n' > "$TEST_DIR/body.txt"
"$VAULT" add bad --desc $'a\tb' --body-file "$TEST_DIR/body.txt" 2>/dev/null
check "tab in --desc rejected" "1" "$?"
"$VAULT" add bad --desc $'a\nb' --body-file "$TEST_DIR/body.txt" 2>/dev/null
check "newline in --desc rejected" "1" "$?"
check "index stays empty after bad desc" "" "$(cat "$VAULT_DIR/index")"
check "no entry file after bad desc" "1" "$([ -f "$VAULT_DIR/entries/bad.age" ]; echo $?)"
teardown

# --- vault setup ---

setup
out=$("$VAULT" 2>&1)
case "$out" in *setup*) ok "usage mentions setup" ;; *) bad "usage mentions setup"; echo "  got: $out" ;; esac
teardown

setup
HOME_DIR="$TEST_DIR/home"; mkdir -p "$HOME_DIR"
# hermetic PATH: fake deps present, but no vault/vault-tui anywhere
mkdir -p "$TEST_DIR/bin"
for t in age age-plugin-se; do
  printf '#!/bin/sh\nexit 0\n' > "$TEST_DIR/bin/$t"; chmod +x "$TEST_DIR/bin/$t"
done
out=$(env HOME="$HOME_DIR" PATH="$TEST_DIR/bin:/usr/bin:/bin" "$VAULT" setup --check 2>&1); rc=$?
check "setup --check with pending steps exits 1" "1" "$rc"
case "$out" in *"[done]    dependencies"*) ok "setup detects deps installed" ;; *) bad "setup detects deps installed"; echo "  got: $out" ;; esac
case "$out" in *"[pending] vault on PATH"*) ok "setup detects vault not on PATH" ;; *) bad "setup detects vault not on PATH"; echo "  got: $out" ;; esac
case "$out" in *"[done]    Secure Enclave key"*) ok "setup detects init done" ;; *) bad "setup detects init done"; echo "  got: $out" ;; esac
case "$out" in *"[pending] backup recipient"*) ok "setup detects backup missing" ;; *) bad "setup detects backup missing"; echo "  got: $out" ;; esac
case "$out" in *"[pending] agent skill"*) ok "setup detects skill missing" ;; *) bad "setup detects skill missing"; echo "  got: $out" ;; esac
case "$out" in *"[pending] TUI"*) ok "setup detects TUI missing" ;; *) bad "setup detects TUI missing"; echo "  got: $out" ;; esac
case "$out" in *"fix: ln -sf"*) ok "setup shows PATH fix hint" ;; *) bad "setup shows PATH fix hint"; echo "  got: $out" ;; esac
case "$out" in *"install-skills.sh"*) ok "setup shows skill fix hint" ;; *) bad "setup shows skill fix hint"; echo "  got: $out" ;; esac
teardown

setup
HOME_DIR="$TEST_DIR/home"; mkdir -p "$HOME_DIR"
out=$(printf '' | HOME="$HOME_DIR" "$VAULT" setup 2>&1); rc=$?
check "non-TTY setup falls back to report, exits 1" "1" "$rc"
case "$out" in *"[pending] backup recipient"*) ok "non-TTY report lists steps" ;; *) bad "non-TTY report lists steps"; echo "  got: $out" ;; esac
teardown

setup
HOME_DIR="$TEST_DIR/home"; mkdir -p "$HOME_DIR"
age-keygen -o "$TEST_DIR/backup-key.txt" 2>/dev/null
age-keygen -y "$TEST_DIR/backup-key.txt" > "$VAULT_DIR/recipient-backup"
out=$(HOME="$HOME_DIR" "$VAULT" setup --check 2>&1)
case "$out" in *"[done]    backup recipient"*) ok "backup detected after adding recipient" ;; *) bad "backup detected after adding recipient"; echo "  got: $out" ;; esac
printf '\n' > "$VAULT_DIR/recipient-backup"
out=$(HOME="$HOME_DIR" "$VAULT" setup --check 2>&1)
case "$out" in *"[pending] backup recipient"*) ok "empty recipient-backup counts as pending" ;; *) bad "empty recipient-backup counts as pending"; echo "  got: $out" ;; esac
teardown

setup
HOME_DIR="$TEST_DIR/home"
mkdir -p "$HOME_DIR/.agents/skills" "$TEST_DIR/bin"
ln -s "$PWD/skill/secret-vault" "$HOME_DIR/.agents/skills/secret-vault"
for t in age age-plugin-se vault vault-tui; do
  printf '#!/bin/sh\nexit 0\n' > "$TEST_DIR/bin/$t"; chmod +x "$TEST_DIR/bin/$t"
done
age-keygen -o "$TEST_DIR/backup-key.txt" 2>/dev/null
age-keygen -y "$TEST_DIR/backup-key.txt" > "$VAULT_DIR/recipient-backup"
out=$(env HOME="$HOME_DIR" PATH="$TEST_DIR/bin:/usr/bin:/bin" "$VAULT" setup --check 2>&1); rc=$?
check "setup --check all done exits 0" "0" "$rc"
case "$out" in *"[pending]"*) bad "no pending steps when all done"; echo "  got: $out" ;; *) ok "no pending steps when all done" ;; esac
teardown

# --- vault rename ---

setup
printf 'x\n' | age -r "$VAULT_TEST_RECIPIENT" -o "$VAULT_DIR/entries/old.age"
printf 'old\told desc\n' > "$VAULT_DIR/index"
"$VAULT" rename old new >/dev/null 2>&1
check "rename exits 0" "0" "$?"
check "rename moves entry file" "0" "$([ -f "$VAULT_DIR/entries/new.age" ]; echo $?)"
check "rename removes old file" "1" "$([ -f "$VAULT_DIR/entries/old.age" ]; echo $?)"
check "rename updates index" "new	old desc" "$(cat "$VAULT_DIR/index")"
out=$("$VAULT" get new)
check "renamed entry still decrypts" "x" "$out"
"$VAULT" rename old again 2>/dev/null
check "rename missing entry exits non-zero" "1" "$?"
printf 'y\n' | age -r "$VAULT_TEST_RECIPIENT" -o "$VAULT_DIR/entries/taken.age"
"$VAULT" rename new taken 2>/dev/null
check "rename to existing name rejected" "1" "$?"
"$VAULT" rename new 'BAD NAME' 2>/dev/null
check "rename to invalid name rejected" "1" "$?"
"$VAULT" rename new new 2>/dev/null
check "rename to same name rejected" "1" "$?"
teardown

# --- security: overwrite/rename gating, desc sanitizer, perms ---

setup
printf 'secret\n' | age -r "$VAULT_TEST_RECIPIENT" -o "$VAULT_DIR/entries/api.age"
printf 'api\ttest api\n' > "$VAULT_DIR/index"
printf 'attacker-content\n' > "$TEST_DIR/evil.txt"
age-keygen -o "$TEST_DIR/wrong-key.txt" 2>/dev/null
# overwrite with a wrong identity must fail (Touch ID stand-in: decryption)
VAULT_TEST_IDENTITY="$TEST_DIR/wrong-key.txt" "$VAULT" edit api --body-file "$TEST_DIR/evil.txt" 2>/dev/null
check "edit --body-file with wrong identity rejected" "1" "$?"
out=$("$VAULT" get api)
check "entry unchanged after rejected edit" "secret" "$out"
VAULT_TEST_IDENTITY="$TEST_DIR/wrong-key.txt" "$VAULT" rename api stolen 2>/dev/null
check "rename with wrong identity rejected" "1" "$?"
check "entry still at old name after rejected rename" "0" "$([ -f "$VAULT_DIR/entries/api.age" ]; echo $?)"
"$VAULT" edit api --body-file "$TEST_DIR/evil.txt" --desc "updated" >/dev/null 2>&1
check "edit --body-file with correct identity works" "0" "$?"
out=$("$VAULT" get api)
check "entry updated after gated edit" "attacker-content" "$out"
teardown

setup
printf 'x\n' > "$TEST_DIR/b.txt"
"$VAULT" add ctl --desc $'bad\x1b]escape' --body-file "$TEST_DIR/b.txt" 2>/dev/null
check "control char in --desc rejected" "1" "$?"
"$VAULT" add bs --desc 'has\nliteral' --body-file "$TEST_DIR/b.txt" >/dev/null 2>&1
check "backslash desc allowed (ENVIRON-safe)" "0" "$?"
check "backslash stored literally in index" 'bs	has\nliteral' "$(cat "$VAULT_DIR/index")"
printf 'x\n' | age -r "$VAULT_TEST_RECIPIENT" -o "$VAULT_DIR/entries/e1.age"
printf 'e1\torig desc\n' >> "$VAULT_DIR/index"
printf 'has\ttab\n' | EDITOR=true "$VAULT" edit e1 >/dev/null 2>&1
check "interactive edit with tab desc exits 0" "0" "$?"
check "interactive edit keeps current desc on invalid input" "e1	orig desc" "$(grep '^e1' "$VAULT_DIR/index")"
teardown

setup
printf 'x\n' > "$TEST_DIR/b.txt"
"$VAULT" add perms --desc "d" --body-file "$TEST_DIR/b.txt" >/dev/null 2>&1
check "vault dir is 700" "700" "$(stat -f %Lp "$VAULT_DIR")"
check "index is 600" "600" "$(stat -f %Lp "$VAULT_DIR/index")"
check "entry file is 600" "600" "$(stat -f %Lp "$VAULT_DIR/entries/perms.age")"
teardown

# --- summary ---
echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
