# toss

**Share any CLI, REPL, TUI, or coding agent over encrypted `tailcat` links — zero backend, zero accounts.**

Live static web viewer: **[https://sahil-ramagiri.github.io/toss](https://sahil-ramagiri.github.io/toss)**

`toss` wraps any local command in a virtual terminal backed by [Charm's `cvt`](https://github.com/charmbracelet/cvt) and exposes it over [Tailscale's `tailcat`](https://github.com/tailscale/tailcat) data plane (WireGuard E2EE + NAT traversal / DERP relay). It prints a compact `tc...` share string that works in both:

- another terminal (`toss join tc...`)
- the **zero-backend static browser viewer** (compiled to Go WASM + `xterm.js`)

## Features

- **Zero backend, zero logins:** Uses `tailcat` (Tailscale's data plane without a control plane).
- **Stream-level permissions:** Read-only by default (`--share=stdout,stderr`), opt-in two-way input (`-i` or `--share=stdin,stdout,stderr`).
- **Late-join snapshots:** `charm.land/cvt` keeps the real terminal screen state, cursor position, and active terminal modes on the host, so viewers joining mid-session immediately see the current TUI or REPL instead of a blank screen.
- **QR codes & clickable links:** Pass `-q` to render a compact terminal QR code and `-w` to pause before launching fullscreen TUIs; web URLs are emitted as OSC 8 terminal hyperlinks.
- **Local session management:** Discover, inspect, stop, or force-kill running `toss` sessions from any other terminal with `toss list`, `toss stop`, and `toss kill`.
- **Drains terminal capability queries:** Safely handles modern TUIs (`opencode`, `claude`, `nvim`) that send DSR/DA/Kitty graphics queries at startup.
- **PTY & pipe modes:** `--mode=pty` (default) for interactive apps; `--mode=pipe` for truly separated `stdout` and `stderr` streams.
- **Privacy-preserving web links:** The `tc...` share string is passed in the URL `#fragment`, so it is never sent to any web server.

## How it works

```mermaid
flowchart LR
    Cmd["CLI / REPL / Agent\n(opencode, claude, nvim, python3)"] --> Runner["toss runner\n(PTY or pipe mode)"]
    Runner --> CVT["charm.land/cvt\n(virtual terminal + snapshot)"]
    CVT --> Hub["Hub\n(stream ACLs + broadcast)"]
    Hub --> TC["tailcat.Server\n(WireGuard E2EE + DERP)"]
    TC -->|"tc... share string"| CLI["toss join tc..."]
    TC -->|"WebSocket via DERP"| Web["Static web viewer\n(toss.wasm + xterm.js)"]
```

## Installation

### macOS & Linux

```bash
curl -fsSL https://sahil-ramagiri.github.io/toss/install.sh | sh
```

Installs the latest release binary to `~/.local/bin/toss` and verifies its SHA256 checksum. You can customize the target directory or pin a version:

```bash
curl -fsSL https://sahil-ramagiri.github.io/toss/install.sh | TOSS_INSTALL_DIR=/usr/local/bin TOSS_VERSION=v0.2.0 sh
```

### Windows (PowerShell)

```powershell
irm https://sahil-ramagiri.github.io/toss/install.ps1 | iex
```

Installs `toss.exe` to `%LOCALAPPDATA%\toss\bin`, verifies its SHA256 checksum, and adds it to your user `PATH` (no admin required). Override with `$env:TOSS_INSTALL_DIR` or `$env:TOSS_VERSION`.

### With Go (1.27+)

```bash
go install github.com/sahil-ramagiri/toss/cmd/toss@latest
```

### Prebuilt binaries

Download archives and `checksums.txt` for Linux (`amd64`/`arm64`), macOS (`amd64`/`arm64`), and Windows (`amd64`/`arm64`) directly from [GitHub Releases](https://github.com/sahil-ramagiri/toss/releases/latest).

### Build from source

```bash
git clone https://github.com/sahil-ramagiri/toss.git
cd toss
make build wasm
```

## Quickstart

### Share a command

```bash
# Share a Python REPL (read-only default)
toss --share=stdout,stderr -- python3

# Share an AI coding agent or editor (two-way interactive)
# Use -w to pause before launch (so fullscreen TUIs don't hide the link) and -q for a QR code
toss -i -w -q -- opencode
toss -i -- claude
toss --share=stdin,stdout,stderr -- nvim

# Separate stdout/stderr in pipe mode
toss --mode=pipe --share=stdout,stderr -- sh -c 'echo out; echo err >&2'

# Use a custom self-hosted static viewer URL
toss --web-url=https://your-site.example -- python3
```

### Manage active sessions

Every running `toss` share process registers itself locally so you can inspect or stop sessions from another terminal or tmux pane (especially useful for fullscreen apps like `opencode` or `nvim`):

```bash
# List active sessions with their ID, command, uptime, CLI join command, and web URL
toss list            # alias: toss ls
toss list -q         # also show QR code for each active session
toss list --json     # machine-readable JSON output

# Gracefully stop (SIGTERM) one or more sessions, or all sessions
toss stop <id> [<id>...]
toss stop -a         # or --all

# Force-kill (SIGKILL) one or more sessions, or all sessions
toss kill <id> [<id>...]
toss kill -a         # or --all
```

### Join from another terminal

```bash
toss join tc...
```

### CLI reference

| Command | Description |
| --- | --- |
| `toss [flags] -- <cmd> [args...]` | Share a command (`-i` interactive stdin, `-w` wait for Enter before launch, `-q` show QR code, `--share`, `--mode`, `--web-url`, `-v`) |
| `toss join [-v] <tc-addr>` | Connect to a shared session from another terminal |
| `toss list [-q] [--json]` | List active local sessions (alias: `toss ls`) |
| `toss stop <id...> \| -a \| --all` | Gracefully stop active local session(s) |
| `toss kill <id...> \| -a \| --all` | Force-kill active local session(s) |

### Host your own static viewer

The `web/` directory is completely static — deploy it to GitHub Pages, Cloudflare Pages, or serve locally:

```bash
python3 -m http.server 8080 -d web
```

Then open `http://localhost:8080` and paste the `tc...` share string.

## Comparison

| Tool | Transport | Zero backend | Late-join snapshot | Stream ACLs | Browser + CLI |
| --- | --- | --- | --- | --- | --- |
| `tmate` / `upterm` | SSH relay | No | Yes (tmux) | Partial | Mostly CLI |
| `sshx` | Custom relay | No | Yes | No | Browser |
| `ttyd` / `gotty` | Local HTTP/WS | Bring tunnel | No | Read-only flag | Browser |
| `tailcat` | WireGuard / DERP | Yes | No (raw bytes) | No | CLI + demo |
| **`toss`** | **WireGuard / DERP (`tailcat`)** | **Yes** | **Yes (`cvt`)** | **Yes (`stdin`/`stdout`/`stderr`)** | **Both** |

## Security

- Treat `tc...` share strings like **secrets** — they embed the ephemeral WireGuard public key and pre-shared key needed to connect to the session.
- Sessions are **read-only by default** (`--share=stdout,stderr`). Remote typing and terminal resize events are strictly dropped by the host unless `--share=stdin` or `-i` is explicitly set.
- Browser connections relay encrypted WireGuard packets through DERP WebSockets (browsers cannot open raw UDP sockets); native `toss join` attempts direct peer-to-peer UDP hole punching first.

## Development

```bash
make test    # Run unit and integration tests
make build   # Build bin/toss
make wasm    # Build web/toss.wasm and copy wasm_exec.js
```

## License

[MIT](LICENSE)
