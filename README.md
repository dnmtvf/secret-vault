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
  With `--code`, a dialog shows the session code and entry name first — an AI
  agent announces the code in its session so you can verify who is asking.
- `vault edit <name>` — edit entry in $EDITOR
- `vault remove <name>` — delete entry (asks confirmation)

Set `VAULT_DIR` to use a non-default location (default `~/.vault`).

## Backup (recommended)

The Secure Enclave key cannot leave this Mac. `vault setup` offers to create
a passphrase-protected backup recipient: the identity is encrypted to
`~/.vault/identity-backup.txt.age` and its public key stored in
`~/.vault/recipient-backup`. Keep both the file and the passphrase off this
Mac (e.g. in a password manager) so a dead Mac doesn't lose your secrets.

While `recipient-backup` exists, every new/edited entry encrypts to BOTH keys.
Re-add existing entries with `vault edit` to cover them.

## Tests

`tests/run.sh` — runs fully without Touch ID using a test age key.

## TUI

Interactive management UI (browse, copy secrets to clipboard with a 45s
auto-clear, add/edit forms, delete with confirmation):

```sh
cd tui && go build -o vault-tui . && ln -sf "$PWD/vault-tui" ~/.local/bin/vault-tui
vault-tui
```

Requires the `vault` CLI on PATH (`VAULT_BIN` overrides). All operations go
through the CLI — Touch ID gates every decrypt.
