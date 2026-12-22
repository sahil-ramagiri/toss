(() => {
  const addrInput = document.getElementById("addr-input");
  const connectBtn = document.getElementById("connect-btn");
  const disconnectBtn = document.getElementById("disconnect-btn");
  const statusLine = document.getElementById("status-line");
  const statusDot = document.getElementById("status-dot");
  const modeBadge = document.getElementById("mode-badge");
  const permBadge = document.getElementById("perm-badge");

  const term = new window.Terminal({
    cursorBlink: true,
    convertEol: true,
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, monospace",
    fontSize: 13,
    theme: {
      background: "#0d1117",
      foreground: "#e6edf3",
      cursor: "#58a6ff",
    },
  });
  const fitAddon = window.FitAddon ? new window.FitAddon.FitAddon() : null;
  if (fitAddon) term.loadAddon(fitAddon);
  term.open(document.getElementById("terminal"));
  if (fitAddon) fitAddon.fit();

  let session = null;
  let allowStdin = false;
  let isPipeMode = false;
  let wasmReady = false;

  function setStatus(text, level) {
    statusLine.textContent = text;
    statusDot.className = "dot" + (level ? " " + level : "");
  }

  function resetBadges() {
    modeBadge.classList.add("hidden");
    permBadge.classList.add("hidden");
    permBadge.className = "badge hidden";
  }

  term.onData((data) => {
    if (session && allowStdin) {
      session.sendStdin(data);
    }
  });

  window.addEventListener("resize", () => {
    if (!session || isPipeMode) {
      if (fitAddon) fitAddon.fit();
      return;
    }
    if (allowStdin && fitAddon) {
      const prevCols = term.cols;
      const prevRows = term.rows;
      fitAddon.fit();
      if (term.cols !== prevCols || term.rows !== prevRows) {
        session.sendResize(term.cols, term.rows);
      }
    }
  });

  function disconnect() {
    if (session) {
      session.close();
      session = null;
    }
    allowStdin = false;
    isPipeMode = false;
    disconnectBtn.classList.add("hidden");
    connectBtn.classList.remove("hidden");
    resetBadges();
  }

  function connect(rawAddr) {
    const addr = rawAddr.trim().replace(/^#/, "");
    if (!addr) {
      setStatus("Paste a tailcat share string (tc...) first.", "warn");
      return;
    }
    if (!wasmReady) {
      setStatus("WASM runtime is still loading…", "warn");
      return;
    }
    disconnect();
    window.location.hash = addr;
    term.clear();
    term.focus();
    connectBtn.classList.add("hidden");
    disconnectBtn.classList.remove("hidden");
    setStatus("Connecting over tailcat (DERP)...", "warn");

    session = window.tossConnect(addr, {
      onStatus(msg) {
        setStatus(msg, "warn");
      },
      onHello(raw) {
        const hello = JSON.parse(raw);
        allowStdin = Boolean(hello.share && hello.share.stdin);
        isPipeMode = hello.mode === "pipe";
        term.options.convertEol = isPipeMode;
        const cmd = (hello.command || []).join(" ");
        modeBadge.textContent = hello.mode || "pty";
        modeBadge.classList.remove("hidden");
        permBadge.textContent = allowStdin ? "two-way (stdin enabled)" : "read-only";
        permBadge.className = "badge " + (allowStdin ? "rw" : "ro");
        if (isPipeMode) {
          if (fitAddon) fitAddon.fit();
        } else if (hello.cols && hello.rows) {
          term.resize(hello.cols, hello.rows);
        }
        setStatus(`Connected: ${cmd || "session"}`, "ok");
        term.focus();
      },
      onSnapshot(raw) {
        const snap = JSON.parse(raw);
        if (!isPipeMode && snap.cols > 0 && snap.rows > 0) {
          term.resize(snap.cols, snap.rows);
        }
        term.reset();
        let seq = "";
        if (snap.altScreen) {
          seq += "\x1b[?1049h";
        }
        if (snap.ansi) {
          // Paint full-width snapshot lines with auto-wrap disabled so padded
          // rows never wrap, then restore cursor position, visibility, and modes.
          const normalized = snap.ansi.replace(/\r?\n/g, "\r\n");
          seq += "\x1b[H\x1b[?7l" + normalized + "\x1b[?7h";
        }
        const row = (snap.cursorY || 0) + 1;
        const col = (snap.cursorX || 0) + 1;
        seq += `\x1b[${row};${col}H`;
        seq += snap.cursorHidden ? "\x1b[?25l" : "\x1b[?25h";
        if (snap.modesAnsi) {
          seq += snap.modesAnsi;
        }
        term.write(seq);
        term.focus();
      },
      onStdout(data) {
        term.write(data);
      },
      onStderr(data) {
        term.write(data);
      },
      onResize(raw) {
        const r = JSON.parse(raw);
        if (r.cols > 0 && r.rows > 0) {
          term.resize(r.cols, r.rows);
        }
      },
      onExit(code) {
        setStatus(`Process exited with code ${code}.`, code === 0 ? "ok" : "warn");
        disconnect();
      },
      onError(err) {
        setStatus(String(err), "err");
      },
      onClose() {
        if (session) {
          session = null;
          allowStdin = false;
          disconnectBtn.classList.add("hidden");
          connectBtn.classList.remove("hidden");
        }
      },
    });
  }

  connectBtn.addEventListener("click", () => connect(addrInput.value));
  disconnectBtn.addEventListener("click", () => {
    disconnect();
    setStatus("Disconnected.", "");
  });
  addrInput.addEventListener("keydown", (e) => {
    if (e.key === "Enter") connect(addrInput.value);
  });

  async function initWasm() {
    if (!window.Go) {
      setStatus("Missing wasm_exec.js — run `make wasm` first.", "err");
      return;
    }
    try {
      const go = new window.Go();
      const res = await fetch("toss.wasm?v=3");
      if (!res.ok) throw new Error(`HTTP ${res.status} fetching toss.wasm`);
      const bytes = await res.arrayBuffer();
      const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
      go.run(instance);
      wasmReady = true;
      connectBtn.disabled = false;
      connectBtn.textContent = "Connect";
      setStatus("Ready. Paste a tc... share string to connect.", "ok");

      const hash = window.location.hash.replace(/^#/, "").trim();
      if (hash) {
        addrInput.value = hash;
        connect(hash);
      }
    } catch (err) {
      setStatus(`Failed to load toss.wasm: ${err.message}`, "err");
    }
  }

  initWasm();
})();
