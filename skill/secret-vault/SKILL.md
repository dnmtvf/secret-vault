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
   `vault remove` — including the non-interactive `--desc`/`--body-file`
   flag forms. If a secret is missing or wrong, ask the human to fix it.
7. If `vault get` fails or the Touch ID prompt is declined, do NOT retry in a
   loop — stop and ask the human.
8. Never read `~/.vault/identity.txt` or decrypt `.age` files with anything
   other than `vault get`.
