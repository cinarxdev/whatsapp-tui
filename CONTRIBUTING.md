# Contributing

Thanks for taking a look. Bug reports, small fixes and translations are all welcome.

## Before you start

- Use `watui --demo` while working on the interface. It runs on made-up chats, so nothing reaches a real person.
- Run `go vet ./...` and `go test ./...` before opening a pull request. The tests drive the interface with the demo account and check every frame at several terminal sizes.
- Keep pull requests focused on one change.

## Where things live

| Folder | What it does |
|---|---|
| `internal/tui` | The interface: layout, drawing, keys, mouse, panels, animations |
| `internal/wacli` | Runs wacli commands and reads its SQLite store read-only for reactions, receipts, names and polls |
| `internal/media` | Audio playback, video frames, pictures (block characters and Sixel), recording, file pickers, notifications |
| `internal/console` | Windows console input, and drawing Sixel pictures over the text |
| `internal/i18n` | All interface text in Turkish and English |
| `internal/demo` | The demo account |
| `docs/ARAYUZ.md` | How the interface is meant to behave (in Turkish) |

## Text and translations

Every string shown to the user goes through `i18n.T`. Add new keys with both a Turkish and an English text; the test suite fails when the English one is missing. Keep texts short and plain.

## Reporting bugs

Please include your operating system, terminal, wacli version (`wacli --version`) and steps to reproduce. Don't paste real messages or phone numbers; reproduce with `--demo` when you can.
