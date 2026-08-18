# secret-vault

Per-entry encrypted secrets for you and your AI agents, gated by Touch ID
(Secure Enclave) via [age](https://age-encryption.org) +
[age-plugin-se](https://github.com/remko/age-plugin-se).

Each entry bundles credentials with agent-facing instructions. Decryption of
an entry always requires biometric confirmation — an AI agent can request a
secret, but only you can release it.

## Install

```sh
./vault setup
```

One guided wizard covers everything: dependencies (`age` + `age-plugin-se`
via Homebrew), putting `vault` on PATH, creating the Secure Enclave key,
adding a backup recipient, installing the agent skill, and building the TUI.
Each step shows as `[done]` or `[pending]` and asks before changing anything.

Re-run `vault setup` any time — it's idempotent and doubles as a doctor.
`vault setup --check` (or any non-interactive run) just prints the status
report with fix hints and exits non-zero while steps are pending.

To manage the agent skill manually (Kimi Code `~/.agents/skills` always;
Claude Code, Codex, Gemini when their config dirs exist):

```sh
./install-skills.sh                          # symlink the skill everywhere
./install-skills.sh --agents-md AGENTS.md    # optionally add a pointer to a project's AGENTS.md
```

## Usage

- `vault list` — show entries (name + description), no Touch ID
- `vault add <name>` — create entry in $EDITOR (credentials + instructions)
- `vault get [--code NNNN] <name>` — decrypt entry to stdout (Touch ID prompt).
  Every `get` shows a notification naming the entry; with `--code` it also
  carries the session code an AI agent announced, so you can verify who is
  asking. Agents must always use `--code`; human flows (TUI) may omit it.
- `vault edit <name>` — edit entry in $EDITOR (Touch ID: overwriting an
  existing entry always requires decryption first)
- `vault rename <old> <new>` — rename entry (Touch ID: proves key possession)
- `vault remove <name>` — delete entry (asks confirmation)

Set `VAULT_DIR` to use a non-default location (default `~/.vault`).

## Backup (recommended)

The Secure Enclave key cannot leave this Mac. `vault setup` offers to create
a passphrase-protected backup recipient: the identity is encrypted to
`~/.vault/identity-backup.txt.age` and its public key stored in
`~/.vault/recipient-backup`. Keep both the file and the passphrase off this
Mac (e.g. in a password manager) so a dead Mac doesn't lose your secrets.

While `recipient-backup` exists (and contains an `age1...` key — `vault
setup --check` verifies this), every new/edited entry encrypts to BOTH keys.
Re-save existing entries with `vault edit` to cover them.

If the public key is ever lost, re-derive it from the backup identity:

```sh
age -d ~/.vault/identity-backup.txt.age | age-keygen -y > ~/.vault/recipient-backup
```

On a new Mac: `vault init` there, restore the backup identity with the
passphrase, decrypt each entry with it, and re-encrypt to the new key.

## Tests

`tests/run.sh` — runs fully without Touch ID using a test age key.

## TUI

Interactive management UI (browse, copy secrets to clipboard with a 45s
auto-clear, add/edit forms — including renaming from the edit form, delete
with confirmation). Every decrypt still shows the macOS notification:

```sh
cd tui && go build -o vault-tui . && ln -sf "$PWD/vault-tui" ~/.local/bin/vault-tui
vault-tui
```

Requires the `vault` CLI on PATH (`VAULT_BIN` overrides). All operations go
through the CLI — Touch ID gates every decrypt.

Keys: `enter` copy secret · `a` add · `e` edit (name field editable = rename)
· `d` delete · type to filter · `q` quit (clears clipboard).
