(() => {
  const addrInput = document.getElementById("addr-input");
  const connectBtn = document.getElementById("connect-btn");
  const disconnectBtn = document.getElementById("disconnect-btn");
  const statusLine = document.getElementById("status-line");
  const statusDot = document.getElementById("status-dot");
  const windowTitleText = document.getElementById("window-title-text");
  const dimsLabel = document.getElementById("dims-label");
  const modeBadge = document.getElementById("mode-badge");
  const permBadge = document.getElementById("perm-badge");
  const copyLinkBtn = document.getElementById("copy-link-btn");
  const copyLinkLabel = document.getElementById("copy-link-label");

  const dotClose = document.getElementById("dot-close");
  const dotFit = document.getElementById("dot-fit");
  const dotExpand = document.getElementById("dot-expand");

  const installModal = document.getElementById("install-modal");
  const installBtn = document.getElementById("install-btn");
  const footerInstallBtn = document.getElementById("footer-install-btn");
  const installCloseBtn = document.getElementById("install-close-btn");
  const themeButtons = Array.from(document.querySelectorAll("[data-theme-choice]"));

  const XTERM_THEMES = {
    dark: {
      background: "#0c1017",
      foreground: "#e6edf3",
      cursor: "#58a6ff",
      cursorAccent: "#0c1017",
      selectionBackground: "rgba(88, 166, 255, 0.28)",
      black: "#161b22",
      red: "#ff7b72",
      green: "#3fb950",
      yellow: "#d29922",
      blue: "#58a6ff",
      magenta: "#bc8cff",
      cyan: "#39c5cf",
      white: "#b1bac4",
      brightBlack: "#6e7681",
      brightRed: "#ffa198",
      brightGreen: "#56d364",
      brightYellow: "#e3b341",
      brightBlue: "#79c0ff",
      brightMagenta: "#d2a8ff",
      brightCyan: "#56d4dd",
      brightWhite: "#f0f6fc",
    },
    light: {
      background: "#ffffff",
      foreground: "#1f2328",
      cursor: "#2563eb",
      cursorAccent: "#ffffff",
      selectionBackground: "rgba(37, 99, 235, 0.20)",
      black: "#24292f",
      red: "#cf222e",
      green: "#116329",
      yellow: "#9a6700",
      blue: "#0969da",
      magenta: "#8250df",
      cyan: "#1b7c83",
      white: "#6e7781",
      brightBlack: "#57606a",
      brightRed: "#a40e26",
      brightGreen: "#1a7f37",
      brightYellow: "#bf8700",
      brightBlue: "#218bff",
      brightMagenta: "#a475f9",
      brightCyan: "#3192aa",
      brightWhite: "#8c959f",
    },
  };

  const systemDarkQuery = window.matchMedia("(prefers-color-scheme: dark)");

  function getStoredThemePref() {
    try {
      return localStorage.getItem("toss-theme") || "system";
    } catch (_) {
      return "system";
    }
  }

  function resolveTheme(pref) {
    if (pref === "dark" || pref === "light") return pref;
    return systemDarkQuery.matches ? "dark" : "light";
  }

  const initialPref = getStoredThemePref();
  const initialTheme = resolveTheme(initialPref);

  const term = new window.Terminal({
    cursorBlink: true,
    convertEol: true,
    fontFamily: '"JetBrains Mono", ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, monospace',
    fontSize: 13,
    lineHeight: 1.22,
    theme: XTERM_THEMES[initialTheme],
  });
  const fitAddon = window.FitAddon ? new window.FitAddon.FitAddon() : null;
  if (fitAddon) term.loadAddon(fitAddon);
  term.open(document.getElementById("terminal"));
  if (fitAddon) fitAddon.fit();

  function applyTheme(pref) {
    const resolved = resolveTheme(pref);
    document.documentElement.dataset.theme = resolved;
    document.documentElement.dataset.themePref = pref;
    term.options.theme = XTERM_THEMES[resolved];
    themeButtons.forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.themeChoice === pref);
    });
    try {
      localStorage.setItem("toss-theme", pref);
    } catch (_) {}
  }

  applyTheme(initialPref);
  themeButtons.forEach((btn) => {
    btn.addEventListener("click", () => applyTheme(btn.dataset.themeChoice));
  });
  systemDarkQuery.addEventListener("change", () => {
    if (getStoredThemePref() === "system") {
      applyTheme("system");
    }
  });

  let session = null;
  let allowStdin = false;
  let isPipeMode = false;
  let wasmReady = false;
  let activeCmd = "";

  function updateDimsLabel() {
    dimsLabel.textContent = `${term.cols}×${term.rows}`;
  }
  updateDimsLabel();

  function setStatus(text, level) {
    statusLine.textContent = text;
    statusDot.className = "dot" + (level ? " " + level : "");
  }

  function setWindowTitle(text) {
    windowTitleText.textContent = text;
  }

  function resetBadges() {
    modeBadge.classList.add("hidden");
    permBadge.classList.add("hidden");
    permBadge.className = "badge hidden";
    copyLinkBtn.classList.add("hidden");
  }

  term.onData((data) => {
    if (session && allowStdin) {
      session.sendStdin(data);
    }
  });

  function fitTerminal(notifyHost) {
    if (!fitAddon) return;
    const prevCols = term.cols;
    const prevRows = term.rows;
    fitAddon.fit();
    updateDimsLabel();
    if (notifyHost && session && allowStdin && !isPipeMode && (term.cols !== prevCols || term.rows !== prevRows)) {
      session.sendResize(term.cols, term.rows);
    }
  }

  window.addEventListener("resize", () => {
    if (!session || isPipeMode) {
      fitTerminal(false);
      return;
    }
    if (allowStdin) {
      fitTerminal(true);
    }
  });

  dotClose.addEventListener("click", () => {
    if (session) {
      disconnect();
      setStatus("Disconnected.", "");
    }
  });

  dotFit.addEventListener("click", () => {
    fitTerminal(allowStdin);
    term.focus();
  });

  dotExpand.addEventListener("click", () => {
    document.body.classList.toggle("expanded");
    requestAnimationFrame(() => {
      if (!session || isPipeMode || allowStdin) {
        fitTerminal(allowStdin);
      }
    });
  });

  copyLinkBtn.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(window.location.href);
      copyLinkLabel.textContent = "Copied!";
      setTimeout(() => {
        copyLinkLabel.textContent = "Copy URL";
      }, 1600);
    } catch (_) {}
  });

  // Install modal controls
  function openInstallModal() {
    installModal.classList.remove("hidden");
  }
  function closeInstallModal() {
    installModal.classList.add("hidden");
  }
  installBtn.addEventListener("click", openInstallModal);
  footerInstallBtn.addEventListener("click", openInstallModal);
  installCloseBtn.addEventListener("click", closeInstallModal);
  installModal.addEventListener("click", (e) => {
    if (e.target === installModal) closeInstallModal();
  });
  window.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !installModal.classList.contains("hidden")) {
      closeInstallModal();
    }
  });
  document.querySelectorAll(".copy-cmd-btn").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const text = btn.dataset.copy;
      if (!text) return;
      try {
        await navigator.clipboard.writeText(text);
        const prev = btn.textContent;
        btn.textContent = "Copied!";
        setTimeout(() => {
          btn.textContent = prev;
        }, 1400);
      } catch (_) {}
    });
  });

  function disconnect() {
    if (session) {
      session.close();
      session = null;
    }
    allowStdin = false;
    isPipeMode = false;
    activeCmd = "";
    disconnectBtn.classList.add("hidden");
    connectBtn.classList.remove("hidden");
    setWindowTitle("toss — ready");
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
    copyLinkBtn.classList.remove("hidden");
    setWindowTitle("toss — connecting…");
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
        activeCmd = (hello.command || []).join(" ") || "session";
        modeBadge.textContent = hello.mode || "pty";
        modeBadge.classList.remove("hidden");
        permBadge.textContent = allowStdin ? "two-way" : "read-only";
        permBadge.className = "badge " + (allowStdin ? "rw" : "ro");
        if (isPipeMode) {
          fitTerminal(false);
        } else if (hello.cols && hello.rows) {
          term.resize(hello.cols, hello.rows);
          updateDimsLabel();
        }
        setWindowTitle(`toss — ${activeCmd}`);
        setStatus(`Connected: ${activeCmd}`, "ok");
        term.focus();
      },
      onSnapshot(raw) {
        const snap = JSON.parse(raw);
        if (!isPipeMode && snap.cols > 0 && snap.rows > 0) {
          term.resize(snap.cols, snap.rows);
          updateDimsLabel();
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
          updateDimsLabel();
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
          isPipeMode = false;
          disconnectBtn.classList.add("hidden");
          connectBtn.classList.remove("hidden");
          setWindowTitle("toss — disconnected");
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
      const res = await fetch("toss.wasm?v=4");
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
