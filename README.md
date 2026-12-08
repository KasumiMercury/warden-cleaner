# warden-cleaner

A TUI that finds duplicate logins in a Bitwarden or Vaultwarden vault, typically left behind by importing passwords from several browsers, and moves the extra copies to the trash.

It talks to the vault only through the official Bitwarden CLI (`bw serve`), so it works with both Bitwarden and Vaultwarden.

## How it works

- **Grouping**: login items are grouped by normalized host (scheme, `www.`, path and default ports removed; other ports kept) and username. The item name is ignored, since each browser names entries differently.
- **Choosing the item to keep**, judged on each item by itself:
  1. An item with a passkey (`login.fido2Credentials`)
  2. An item edited after the import (it has password history, or `revisionDate - creationDate` is above `-threshold`)
  3. Otherwise the oldest item
- **auto groups**: every item has the same username, password, TOTP, notes and hosts, and the item to keep is unambiguous. The item to keep is preselected.
- **review groups**: contents differ, several items have passkeys or edits, or the signals point at different items. Nothing is selected; you choose the item to keep, or leave the group skipped.
- Items are only **moved to the trash**, never deleted permanently, and never edited.
- Organization items, items with attachments, items without URIs, and non-login items are left alone (only counted).

## Requirements

- [Bitwarden CLI](https://bitwarden.com/help/cli/) (`bw`) logged in to your server and unlocked

## Install

```sh
go install github.com/KasumiMercury/warden-cleaner@latest
```

Or download a binary from [Releases](https://github.com/KasumiMercury/warden-cleaner/releases).

## Usage

Back up your vault first (`bw export`, or a server-side backup for Vaultwarden).

```sh
bw config server https://vault.example.com   # Vaultwarden only
bw login
export BW_SESSION="$(bw unlock --raw)"
warden-cleaner
bw lock
```

warden-cleaner starts `bw serve` on a random `127.0.0.1` port and stops it on exit. While it runs, any local process can use the unlocked vault through that port.

| Flag | Default | Meaning |
|---|---|---|
| `-url` | (start `bw serve`) | Use an already running `bw serve`, e.g. `http://127.0.0.1:8087` |
| `-threshold` | `5s` | An item counts as edited after import when `revisionDate - creationDate` exceeds this |

Keys:

| Screen | Keys |
|---|---|
| Group list | `↑`/`↓` move, `enter` open, `x` review and run, `q` quit |
| Group detail | `↑`/`↓` move, `enter`/`space` keep this item, `s` skip the group, `esc`/`backspace` back |
| Confirm | `↑`/`↓` scroll, `y` move to trash, `n` back |

On the first run, browse the groups without pressing `x` to check that the grouping and the suggestions make sense.

## Limitations

- Fields are not merged: URIs that only the trashed copy had (a login page path, for example) stay with the trashed item.
- Items are moved to the trash one by one.

## Development

```sh
go test ./...
golangci-lint run
```

Pushing a `v*` tag releases binaries with GoReleaser (`.github/workflows/release.yml`).
