# Secret Vault — Design

**Date:** 2026-08-17
**Status:** Approved design, pending implementation plan

## Purpose

A macOS CLI (`vault`) that stores secrets (API keys, passwords, credentials)
plus agent-facing usage instructions in per-entry encrypted files. Decryption
is gated by Touch ID via a Secure Enclave key, so a human approves every
secret access. A companion Kimi Code skill (`secret-vault`) teaches AI agents
to discover and request secrets through `vault` instead of asking the user to
paste them.

## Key decisions (from brainstorming)

- **Crypto:** `age` + [`age-plugin-se`](https://github.com/remko/age-plugin-se).
  Secretive was rejected: it exposes Secure Enclave keys over the SSH agent
  protocol, which is sign-only and cannot decrypt.
- **Granularity:** each entry is encrypted separately — one Touch ID prompt
  decrypts exactly one entry; everything else stays encrypted.
- **Implementation:** bash script wrapping the `age` and `age-plugin-se`
  binaries. No compiled code, no build step.
- **Entry content:** freeform markdown — credentials AND instructions for the
  agent (e.g. "we usually hit the ClickHouse connections limit; delete the
  oldest connection before creating a new one").

## Architecture & storage layout

Vault root defaults to `~/.vault`, overridable via the `VAULT_DIR`
environment variable.

```
~/.vault/
  identity.txt        # age-plugin-se identity (Secure Enclave-bound), chmod 600
  recipient           # public recipient, age1se1... — used for ALL encryption
  recipient-backup    # optional passphrase-protected backup recipient
  index               # plaintext TSV: name<TAB>one-line description
  entries/
    <name>.age        # one encrypted file per entry
```

Decrypted entry content is markdown:

```markdown
# <name>

## Credentials
- KEY=value
- ...

## Agent instructions
<freeform hints, commands, caveats for the agent>
```

Filenames and `index` are plaintext by design: service names are not secret,
values are. The index exists so agents can discover what is available without
decrypting anything.

## Commands

All commands live in a single `vault` bash script (installed on `PATH`, e.g.
symlinked into `~/.local/bin` or `/usr/local/bin`).

### `vault init`

- Verifies `age` and `age-plugin-se` are on `PATH`; prints brew install
  instructions and exits non-zero if missing.
- Runs `age-plugin-se keygen --access-control=any-biometry -o identity.txt`.
- Extracts and stores the public recipient in `recipient`.
- Creates empty `index` and `entries/`.
- Idempotent: refuses to overwrite an existing identity unless `--force`.
- Optionally (interactive prompt): generate a passphrase-protected backup
  recipient (`age-keygen | age -p`) stored as `identity-backup.txt.age`,
  with its public key in `recipient-backup`. When present, all encryption
  targets both recipients.

### `vault list`

- Prints `index` (name + description). No decryption, no Touch ID.

### `vault get [--code NNNN] <name>`

- `age -d -i identity.txt entries/<name>.age` to **stdout only**.
- One Touch ID prompt per call; plaintext never touches disk.
- With `--code NNNN` (exactly 4 digits): before decrypting, show a macOS
  dialog (osascript) — "Session code NNNN requests entry '<name>'" with
  OK/Cancel. Cancel aborts (non-zero exit) before any Touch ID prompt. The
  agent generates the code, announces it in its session output, and passes it;
  the human verifies the code AND the entry name shown in the dialog match
  what the agent announced. (age-plugin-se's Touch ID prompt itself is not
  customizable — verified against its source — so the code lives in this
  vault-owned dialog.)
- The dialog is skipped when `VAULT_TEST_IDENTITY` is set (test mode), so the
  test suite stays headless.
- Errors: missing entry → non-zero exit + list of available names from index;
  cancelled Touch ID (age fails) → non-zero exit with "decryption declined or
  failed"; malformed code → non-zero exit with usage hint.

### `vault add <name>`

- Validates name (`[a-z0-9][a-z0-9-]*`, not already in index).
- Prompts for a one-line description, appends to `index`.
- Opens `$EDITOR` (default `vi`) on a `mktemp` file (mode 600) pre-filled with
  the entry template.
- On editor exit: if file unchanged/empty, abort (and remove index line);
  else encrypt to `entries/<name>.age`, then securely delete temp file.

### `vault edit <name>`

- Decrypts entry to a `mktemp` file (Touch ID), opens `$EDITOR`.
- On save: re-encrypt, securely delete temp.
- Offers to update the index description.

### `vault remove <name>`

- Confirms, deletes `entries/<name>.age`, removes index line.

### Common error handling

- `identity.txt` missing → "run vault init".
- All failures exit non-zero with a one-line message on stderr, so agents can
  parse and react.

## Agent skill: `secret-vault`

Installed at `~/.agents/skills/secret-vault/SKILL.md` (user scope — visible in
every project).

**Frontmatter trigger:** use when the agent needs an API key, password,
credential, or usage instructions for an external service.

**Body rules:**

1. Run `vault list` to see available entries and descriptions.
2. If a match exists, generate a random 4-digit session code, tell the user
   *why* the secret is needed together with the code ("requesting
   `betterstack`, session code 1234"), then run
   `vault get --code <code> <name>`. The human compares the announced code and
   entry name against the vault dialog, then approves via Touch ID — they are
   the gate.
3. Follow the entry's "Agent instructions" section. Use credentials via env
   vars scoped to the single command that needs them. NEVER write secrets
   into files, commits, logs, or chat output beyond what is needed.
4. If no entry matches, ask the human to run `vault add <name>`.
5. Never retry `vault get` after a declined Touch ID prompt — ask the human.
6. Writes are human-only: the agent NEVER runs `vault add`, `vault edit`,
   or `vault remove`. If a secret is missing or wrong, ask the human to
   update the vault.
7. Never read `~/.vault/identity.txt` or attempt to decrypt entries with
   anything other than `vault get`.

## Security rules

- Plaintext persistence: `get` writes to stdout only; `add`/`edit` use
  `mktemp` (mode 600) and `rm -P` the temp file after encryption.
- `identity.txt` is chmod 600. It is Secure Enclave-bound (useless off this
  Mac) but still treated as private.
- Backup: `vault init` recommends (does not force) a second
  passphrase-protected recipient so a dead Mac does not mean lost secrets.
- Threat model explicitly out of scope: a compromised `vault` script or `age`
  binary, and the agent itself seeing the secret after approval (that is the
  feature).

## Testing

- Shell test suite (`tests/`, plain bash asserts; no external framework
  dependency) running against a **passphrase-based age identity** in a
  temporary `VAULT_DIR`, so tests never require Touch ID or a Secure Enclave.
  `vault` reads `VAULT_TEST_IDENTITY`/`VAULT_TEST_RECIPIENT` overrides to
  support this.
- Coverage: init idempotency, add/get round-trip, get of missing entry,
  index sync on add/remove, temp-file cleanup after edit, non-zero exit on
  failed decrypt.
- Final manual smoke test with the real Secure Enclave key.

## Dependencies

- macOS 14+ with a Secure Enclave (Touch ID) for decrypt/keygen.
- `age` (>= 1.3.0) and `age-plugin-se`, both via Homebrew.
