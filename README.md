<p align="center">
  <img src="docs/banner.gif" alt="watui" width="600">
</p>

<h1 align="center">WhatsApp TUI</h1>

<p align="center">
  WhatsApp in your terminal. Chats, voice messages, photos, reactions and read receipts, with the mouse or the keyboard.
</p>

<p align="center">
  <a href="https://github.com/cinarxdev/whatsapp-tui/actions/workflows/ci.yml"><img src="https://github.com/cinarxdev/whatsapp-tui/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/cinarxdev/whatsapp-tui/releases/latest"><img src="https://img.shields.io/github/v/release/cinarxdev/whatsapp-tui?color=25d366" alt="Release"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-555" alt="Windows, macOS, Linux">
  <a href="LICENSE"><img src="https://img.shields.io/github/license/cinarxdev/whatsapp-tui?color=555" alt="MIT license"></a>
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#first-run">First run</a> ·
  <a href="#features">Features</a> ·
  <a href="#keys">Keys</a> ·
  <a href="#privacy">Privacy</a>
</p>

![Group chat with a poll, a reply and reactions](docs/screenshots/chat.png)

It works on top of [wacli](https://wacli.sh), which links to your own account as a WhatsApp Web device and keeps a local copy of your messages. WhatsApp TUI is the interface; wacli does the talking to WhatsApp. The interface speaks English and Turkish.

This is a personal project. It is not made by, affiliated with or endorsed by WhatsApp or Meta.

## Features

**Chats**
- Split view: talk in two or three chats side by side; hide the chat list with Ctrl+B
- Chat list with unread counts on every tab (All, Unread, Contacts, Groups, Channels, Archived; the ones that don't fit go under More), pinned and muted chats, drafts
- Profile pictures in the list, the chat header and next to group messages. Terminals that support Sixel (Windows Terminal 1.22+, WezTerm, foot, iTerm2) show real pictures; others get a block-character version
- Profile pages: common groups, shared media, starred messages, calls, status and details
- Search inside a chat or across all chats, starred messages, call history
- Jump to the first unread message, or to the next chat with unread messages

**Messages**
- Select messages with the mouse or the arrow keys; the view only scrolls when you reach the edge
- Press `i` to see who reacted and who read a message
- Reply, react, forward, copy, edit, delete, vote in polls
- WhatsApp formatting: *bold*, _italic_, ~strikethrough~, `code`, quotes and lists. Links are clickable
- `@mentions` in groups, emoji suggestions while typing (`:fire`), an emoji picker (`Ctrl+E`)

**Media**
- Voice messages play inside the bubble with a waveform: pause, seek, 1.5x and 2x speed
- Photos and stickers appear in the chat; videos and GIFs play in place
- Send photos, videos, documents and voice notes: pick files (`Ctrl+O`), paste a copied picture (`Alt+V`), drag files onto the terminal, or record (`Ctrl+R`)

**Everything else**
- Read receipts go out only when you open a chat on purpose. Moving through the list with the arrow keys never marks anything as read. Turn read receipts off in the settings
- Desktop notifications for new messages while the terminal is in the background
- Eight themes: dark, black, light, Dracula, Catppuccin, Tokyo Night, Nord and Gruvbox (`F2` → Theme). Four animation levels: Off, Low, Medium and High (`F2` → Animations)
- `Ctrl+K` finds any chat or command
- Background sync (off by default) keeps messages up to date while watui is closed

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/details.png" alt="Who reacted and who read a message"></td>
    <td width="50%"><img src="docs/screenshots/voice.png" alt="A voice message playing inside its bubble"></td>
  </tr>
  <tr>
    <td align="center">Press <code>i</code> to see who reacted and who read</td>
    <td align="center">Voice messages play inside the bubble</td>
  </tr>
</table>

![Dracula, Catppuccin, Tokyo Night, Nord and Gruvbox themes](docs/screenshots/themes.png)

<sub>All screenshots come from <code>watui --demo</code>: made-up people, no real account.</sub>

## Requirements

- [wacli](https://wacli.sh), installed and on your `PATH`
- [ffmpeg](https://ffmpeg.org) for voice messages, videos and recording (`ffmpeg`, `ffplay` and `ffprobe` on your `PATH`). Text chats work without it. `winget install Gyan.FFmpeg`, `brew install ffmpeg` or `sudo apt install ffmpeg`
- A terminal with true color and mouse support. On Windows use Windows Terminal

Optional on Linux: `notify-send` for notifications, `zenity` or `kdialog` for the file picker, `wl-clipboard` or `xclip` for pasting pictures. On macOS, `pngpaste` for pasting pictures.

## Install

**Windows** (PowerShell):

```powershell
irm https://raw.githubusercontent.com/cinarxdev/whatsapp-tui/main/install.ps1 | iex
```

**macOS and Linux:**

```bash
curl -fsSL https://raw.githubusercontent.com/cinarxdev/whatsapp-tui/main/install.sh | sh
```

The Windows script puts `watui.exe` in `%LOCALAPPDATA%\Programs\watui` and adds it to your `PATH`. The other one puts `watui` in `~/.local/bin` and tells you if that folder is not on your `PATH` yet.

Neither needs administrator rights. Both check the download against the release checksums. Run the same line again to update. To install a specific version, set `WATUI_VERSION` (for example `v1.0.0`); to use another folder, set `WATUI_DIR`.

**Scoop:**

```powershell
scoop bucket add watui https://github.com/cinarxdev/whatsapp-tui
scoop install watui
```

**Go 1.27.4 or newer:**

```bash
go install github.com/cinarxdev/whatsapp-tui/cmd/watui@latest
```

Or download an archive from the [releases page](https://github.com/cinarxdev/whatsapp-tui/releases) and put `watui` anywhere on your `PATH`.

### Update

Run `watui --update` or open **F2 → Updates** and press Enter. If you installed with Scoop, run `scoop update watui`.

Updating replaces only the program. Your login and messages stay on your computer.

## First run

1. Run `watui`. The first time, it shows a QR code.
2. On your phone, open WhatsApp → **Settings** → **Linked devices** → **Link a device**, and scan the code.
3. wacli downloads your recent chats. After that, `watui` opens straight to your chats.

Your login stays on your computer, in wacli's folder (`~/.wacli`). To unlink, remove the device from **Linked devices** on your phone.

Want to look around first? `watui --demo` opens made-up chats and never connects to WhatsApp.

Options: `--lang en|tr`, `--account NAME` and `--store DIR` (passed to wacli), `--wacli PATH`, `--sync`, `--version`.

### After a long break

WhatsApp hands over missed messages one by one, so a week of them can take minutes. To avoid the wait on Windows, turn on **F2 → Background sync**: a scheduled task fetches messages every 15 minutes without opening a window. It does not show you as online and sends no read receipts. Turning the setting off removes the task; turn it off before you uninstall watui.

On macOS and Linux, run `watui --sync` from cron or a timer:

```bash
*/15 * * * * ~/.local/bin/watui --sync
```

## Keys

Click a chat, type, press Enter. Right-click a message for everything you can do with it, double-click to reply. If you can't find something, press `Ctrl+K`.

| Key | Action |
|---|---|
| `Ctrl+K` | Find a chat or command |
| `\|` | Open the selected chat in split view |
| `Alt+←` / `Alt+→` | Focus the previous or next pane |
| `Alt+1` / `Alt+2` / `Alt+3` | Jump to a pane |
| `Ctrl+W` | Close the active pane |
| `Ctrl+B` | Show or hide the chat list |
| `↑` in an empty message box | Select messages |
| `Enter` | Send; on a selected message: play, open, download |
| `i` | Who reacted and who read |
| `y` `x` `f` `c` `e` `d` | Reply, react, forward, copy, edit, delete |
| `Space` `←` `→` `h` | Pause, seek and change speed while audio plays |
| `Ctrl+O` / `Alt+V` | Attach files / paste a copied picture |
| `Ctrl+R` | Record a voice note |
| `Ctrl+E` | Emoji picker |
| `Ctrl+F` | Search in this chat |
| `Alt+↑` / `Alt+↓` | Previous / next chat with unread messages |
| `F1` / `F2` | Help / settings |

## Privacy

- WhatsApp TUI has no server and no account of its own. Your messages and your login stay on your computer in wacli's store. WhatsApp TUI reads that store in read-only mode and sends messages through wacli.
- watui checks GitHub for a new release at startup and every few hours while it runs (at most once an hour). The request includes your watui version. You can turn it off in **F2 → Check for updates**.
- The released programs contain no account data. Each person links their own phone on first run.
- Profile pictures are downloaded straight from WhatsApp's servers and cached in your user cache folder.
- Links and shared locations open in your browser only when you click them.
- Settings and unsent drafts are kept in your user config folder (`%APPDATA%\whatsapp-tui` on Windows, `~/.config/whatsapp-tui` on Linux).

## Known limits

- WhatsApp does not offer an official API for personal accounts. wacli uses the same protocol as WhatsApp Web. Use it like a normal client; automated bulk messaging can get an account banned.
- wacli only records reactions and read receipts while it is connected. Older ones, made before you started using it, don't show up.
- Calls are not supported; the call history is read-only.

## Development

```bash
go test ./...
go run ./cmd/watui --demo
```

`cmd/watui` is the program. The rest is split into `internal/tui` (interface), `internal/wacli` (wacli commands and read-only store access), `internal/media` (audio, video, pictures, recording, files), `internal/console` (Windows terminal input and Sixel output), `internal/i18n` (texts) and `internal/demo` (the demo account used by `--demo` and the tests). See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE)
