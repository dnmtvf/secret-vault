# Vault TUI — Design

**Date:** 2026-08-17
**Status:** Approved design, pending implementation plan
**Builds on:** `2026-08-17-secret-vault-design.md` (the `vault` CLI is the backend; nothing in it is replaced)

## Purpose

An interactive terminal UI (`vault-tui`) for human management of vault
entries: browse, fuzzy-search, copy a secret to clipboard (Touch ID-gated),
add/edit via in-TUI forms, delete with confirmation. Agents never use the
TUI; the human-only write rule from the base spec is unchanged.

## Key decisions (from brainstorming)

- **Full TUI app** (fzf/gum wrappers rejected by user).
- **Stack:** Go + Bubble Tea (+ bubbles, lipgloss). Single static binary.
- **Secret delivery:** clipboard copy with 45s auto-clear; decrypted content
  is NEVER rendered on screen.
- **Add/edit:** in-TUI forms (no external $EDITOR).

## Architecture

```
tui/                  Go module
  main.go             entry point, program setup
  model.go            root Bubble Tea model, screen stack
  list.go             entry list screen (fuzzy filter, keys)
  form.go             add/edit form (name, description, body textarea)
  confirm.go          delete confirmation dialog
  backend.go          exec wrapper around the `vault` CLI
  clipboard.go        clipboard set + 45s auto-clear (interface for tests)
```

`vault-tui` shells out to the `vault` CLI (resolved on `PATH`,
`VAULT_BIN` env override for tests) for ALL operations. Crypto, index
format, and Touch ID remain solely in the CLI — the TUI holds no crypto
code and never reads `identity.txt` or `.age` files directly.

### CLI extension (part of this project)

The `vault` CLI gains non-interactive write paths so the TUI can submit
form content without `$EDITOR`:

- `vault add <name> --desc "..." --body-file <path>`
- `vault edit <name> --body-file <path> [--desc "..."]`

Both validate the body file is non-empty, reuse the existing
mktemp/`rm -P`/trap hygiene, and keep the interactive editor path as the
default when flags are absent. `vault get` already writes to stdout — the
TUI captures it in memory.

## Screens & flows

### List screen (default)

- Bubble Tea list component: entry name + description (from `vault list`),
  fuzzy filter with `/`.
- Keys: `enter` copy secret · `a` add · `e` edit · `d` delete · `q`/ctrl+c
  quit · `?` help footer toggle.

### Copy secret flow

1. `enter` on entry → status line: "Touch ID required for '<name>'…"
2. Run `vault get <name>` (no `--code` — the operator is the human);
   Touch ID prompt appears as usual.
3. On success: body → clipboard, status "copied '<name>' — clears in 45s".
4. After 45s (injectable clock), clipboard is overwritten with empty
   string; status updates. Quitting the TUI clears immediately.
5. Declined Touch ID (non-zero exit) → status "request declined", no
   clipboard write.

### Add form

Fields in order: name (validated `[a-z0-9][a-z0-9-]*`, duplicates
rejected), description (one line), body (multiline textarea pre-filled
with the Credentials/Agent-instructions template). `ctrl+s` saves via
`vault add --desc --body-file`; `esc` cancels. Validation errors shown
inline.

### Edit form

Same form pre-filled: decrypt via `vault get` first (Touch ID), fields
editable; description pre-filled from the index. `ctrl+s` saves via
`vault edit --body-file --desc`.

### Delete

`d` → confirm dialog ("Delete '<name>'? y/N") → `vault remove` piped a
matching confirmation.

## Error handling

- `vault` binary missing → startup screen with brew/install instructions
  from the README.
- Any non-zero exit from the CLI → status line shows the CLI's stderr
  message verbatim (already `vault: `-prefixed).
- Vault uninitialized (`vault list` fails) → prompt to run `vault init`.

## Security rules

- Decrypted content exists only in process memory and the clipboard;
  never written to disk by the TUI, never rendered on screen — with one
  exception: the edit form's body field, where the human explicitly invoked
  the edit and already passed Touch ID. The copy flow never renders content.
- Clipboard auto-clears after 45s and on quit.
- The TUI never passes `--code` (that flow is agent-facing only).
- All writes go through the CLI's validated non-interactive flags.

## Testing

- Go unit tests (standard `testing`): model state transitions (list →
  form → confirm), form validation (bad name, duplicate, empty body),
  filter behavior, clipboard auto-clear with fake clock/clipboard.
- `backend.go` tested against a fake `vault` shell script (records argv,
  returns canned output) via `VAULT_BIN`.
- CLI extension (`--desc/--body-file`) covered by new cases in the
  existing `tests/run.sh` harness (add via flags round-trip, edit via
  flags, empty body rejected, flags + editor precedence rules).
- Manual smoke test with real Touch ID at the end (human).

## Dependencies

- Go 1.22+ toolchain.
- github.com/charmbracelet/bubbletea, /bubbles, /lipgloss.
- golang.design/x/clipboard (pure Go; sits behind an interface in
  `clipboard.go` so tests inject a fake).
- The `vault` CLI (this repo) on PATH.
