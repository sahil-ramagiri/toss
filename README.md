# toss

**Share any CLI, REPL, TUI, or coding agent over encrypted `tailcat` links — zero backend, zero accounts.**

Live static web viewer: **[https://sahil-ramagiri.github.io/toss](https://sahil-ramagiri.github.io/toss)**

`toss` wraps any local command in a virtual terminal backed by [Charm's `cvt`](https://github.com/charmbracelet/cvt) and exposes it over [Tailscale's `tailcat`](https://github.com/tailscale/tailcat) data plane (WireGuard E2EE + NAT traversal / DERP relay). It prints a compact `tc...` share string that works in both:

- another terminal (`toss join tc...`)
- the **zero-backend static browser viewer** (compiled to Go WASM + `xterm.js`)

## Features

- **Zero backend, zero logins:** Uses `tailcat` (Tailscale's data plane without a control plane).
- **Stream-level permissions:** Read-only by default (`--share=stdout,stderr`), opt-in two-way input (`-i` or `--share=stdin,stdout,stderr`).
- **Late-join snapshots:** `charm.land/cvt` keeps the real terminal screen state on the host, so viewers joining mid-session immediately see the current TUI instead of a blank screen.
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

## Quickstart

### Build from source

Requires Go 1.27+ (or use `go install github.com/sahil-ramagiri/toss/cmd/toss@latest`):

```bash
git clone https://github.com/sahil-ramagiri/toss.git
cd toss
make build wasm
```

### Share a command

```bash
# Share a Python REPL (read-only default)
./bin/toss --share=stdout,stderr -- python3

# Share an AI coding agent or editor (two-way interactive)
./bin/toss -i -- opencode
./bin/toss -i -- claude
./bin/toss --share=stdin,stdout,stderr -- nvim

# Separate stdout/stderr in pipe mode
./bin/toss --mode=pipe --share=stdout,stderr -- sh -c 'echo out; echo err >&2'

# Use a custom self-hosted static viewer URL
./bin/toss --web-url=https://your-site.example -- python3
```

### Join from another terminal

```bash
./bin/toss join tc...
```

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
