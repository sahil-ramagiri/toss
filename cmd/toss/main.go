package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/sahil-ramagiri/toss/internal/proto"
	"github.com/sahil-ramagiri/toss/internal/registry"
	"github.com/sahil-ramagiri/toss/internal/runner"
	"github.com/sahil-ramagiri/toss/internal/transport"
	"golang.org/x/term"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "join":
			os.Exit(runJoin(os.Args[2:]))
		case "list", "ls":
			os.Exit(runList(os.Args[2:]))
		case "stop":
			os.Exit(runStopOrKill("stop", false, os.Args[2:]))
		case "kill":
			os.Exit(runStopOrKill("kill", true, os.Args[2:]))
		}
	}
	os.Exit(runShare(os.Args[1:]))
}

func usage() {
	fmt.Fprintf(os.Stderr, `toss — share any CLI, REPL, TUI, or coding agent over tailcat

Usage:
  toss [flags] -- <command> [args...]
  toss join [flags] <tc-share-string>
  toss list [-q] [--json]
  toss stop <id...> | -a | --all
  toss kill <id...> | -a | --all

Share flags:
  --share string    Comma-separated streams: stdout,stderr,stdin,all (default "stdout,stderr")
  -i                Shorthand to also share stdin (enables two-way interactive mode)
  -w                Wait for Enter before launching the command (useful for fullscreen TUIs)
  -q                Display a QR code for the share URL
  --mode string     Execution mode: pty or pipe (default "pty")
  --web-url string  Optional base URL of your static toss viewer (appends #<tc-addr>)
  -v                Verbose tailcat logging

Examples:
  toss --share=stdout,stderr -- python3
  toss -i -w -q -- opencode
  toss -i -- claude
  toss --share=stdin,stdout,stderr -- nvim
  toss --mode=pipe --share=stderr -- my-server
  toss list
  toss stop 12345
  toss kill --all
  toss join tc...
`)
}

func runShare(args []string) int {
	fs := flag.NewFlagSet("toss", flag.ContinueOnError)
	fs.Usage = usage
	shareSpec := fs.String("share", "stdout,stderr", "streams to share (stdout,stderr,stdin,all)")
	interactive := fs.Bool("i", false, "include stdin (two-way interactive mode)")
	waitBeforeLaunch := fs.Bool("w", false, "wait for Enter before launching command")
	showQR := fs.Bool("q", false, "display a QR code for the share URL")
	mode := fs.String("mode", "pty", "execution mode: pty or pipe")
	webURL := fs.String("web-url", "https://sahil-ramagiri.github.io/toss", "base URL of static web viewer (empty to hide)")
	verbose := fs.Bool("v", false, "verbose tailcat logging")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	cmdArgs := fs.Args()
	if len(cmdArgs) == 0 {
		usage()
		return 2
	}

	share, err := proto.ParseShareSet(*shareSpec)
	if err != nil {
		fmt.Fprintf(os.Stderr, "toss: %v\n", err)
		return 2
	}
	if *interactive {
		share.Stdin = true
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Fprintf(os.Stderr, "toss: starting tailcat listener...\n")
	srv, err := transport.Listen(ctx, *verbose)
	if err != nil {
		fmt.Fprintf(os.Stderr, "toss: tailcat listen failed: %v\n", err)
		return 1
	}
	defer srv.Close()

	addr := srv.Addr()
	fullWebURL := ""
	if *webURL != "" {
		base := strings.TrimRight(*webURL, "/")
		fullWebURL = fmt.Sprintf("%s/#%s", base, addr)
	}

	regPath, err := registry.Register(registry.Session{
		PID:       os.Getpid(),
		Command:   cmdArgs,
		Mode:      *mode,
		Share:     share.String(),
		Addr:      addr,
		WebURL:    fullWebURL,
		StartedAt: time.Now(),
	})
	if err == nil {
		defer registry.Unregister(regPath)
	}

	fmt.Fprintf(os.Stderr, "\ntoss sharing: %s (mode=%s, share=%s)\n", strings.Join(cmdArgs, " "), *mode, share)
	fmt.Fprintf(os.Stderr, "  cli:  toss join %s\n", addr)
	if fullWebURL != "" {
		fmt.Fprintf(os.Stderr, "  web:  %s\n", formatLink(os.Stderr, fullWebURL))
	} else {
		fmt.Fprintf(os.Stderr, "  addr: %s\n", addr)
	}
	if *showQR {
		qrTarget := fullWebURL
		if qrTarget == "" {
			qrTarget = addr
		}
		if qrStr, err := renderQR(qrTarget); err == nil {
			fmt.Fprintln(os.Stderr)
			fmt.Fprint(os.Stderr, qrStr)
		}
	}
	fmt.Fprintln(os.Stderr)

	if *waitBeforeLaunch {
		if !waitForEnter(ctx, cmdArgs[0]) {
			return 130
		}
	}

	sess, err := runner.Start(ctx, runner.Options{
		Command: cmdArgs,
		Mode:    *mode,
		Share:   share,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "toss: failed to start command: %v\n", err)
		return 1
	}
	defer sess.Hub.Close()

	go func() {
		for {
			conn, err := srv.Accept()
			if err != nil {
				return
			}
			go sess.Hub.HandleConn(conn)
		}
	}()

	return sess.Wait()
}

func waitForEnter(ctx context.Context, cmdName string) bool {
	fmt.Fprintf(os.Stderr, "Press Enter to launch %s (or Ctrl+C to cancel)... ", cmdName)
	done := make(chan bool, 1)
	go func() {
		_, err := bufio.NewReader(os.Stdin).ReadBytes('\n')
		done <- err == nil
	}()
	select {
	case <-ctx.Done():
		fmt.Fprintln(os.Stderr)
		return false
	case ok := <-done:
		return ok
	}
}

func runList(args []string) int {
	fs := flag.NewFlagSet("toss list", flag.ContinueOnError)
	showQR := fs.Bool("q", false, "also display a QR code for each active session")
	asJSON := fs.Bool("json", false, "output active sessions as JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	sessions, err := registry.List()
	if err != nil {
		fmt.Fprintf(os.Stderr, "toss: list failed: %v\n", err)
		return 1
	}

	if *asJSON {
		if sessions == nil {
			sessions = []registry.Session{}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(sessions); err != nil {
			fmt.Fprintf(os.Stderr, "toss: encode json: %v\n", err)
			return 1
		}
		return 0
	}

	if len(sessions) == 0 {
		fmt.Fprintln(os.Stdout, "No active toss sessions.")
		return 0
	}

	fmt.Fprintf(os.Stdout, "Active toss sessions (%d):\n", len(sessions))
	for _, s := range sessions {
		up := formatUptime(time.Since(s.StartedAt))
		fmt.Fprintf(os.Stdout, "\n[ID %d] %s (mode=%s, share=%s, up %s)\n",
			s.PID, strings.Join(s.Command, " "), s.Mode, s.Share, up)
		fmt.Fprintf(os.Stdout, "  cli:  toss join %s\n", s.Addr)
		if s.WebURL != "" {
			fmt.Fprintf(os.Stdout, "  web:  %s\n", formatLink(os.Stdout, s.WebURL))
		}
		if *showQR {
			qrTarget := s.WebURL
			if qrTarget == "" {
				qrTarget = s.Addr
			}
			if qrStr, err := renderQR(qrTarget); err == nil {
				fmt.Fprintln(os.Stdout)
				fmt.Fprint(os.Stdout, qrStr)
			}
		}
	}
	return 0
}

func runStopOrKill(verb string, force bool, args []string) int {
	fs := flag.NewFlagSet("toss "+verb, flag.ContinueOnError)
	allShort := fs.Bool("a", false, verb+" all active toss sessions")
	allLong := fs.Bool("all", false, verb+" all active toss sessions")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	all := *allShort || *allLong
	idArgs := fs.Args()

	if !all && len(idArgs) == 0 {
		fmt.Fprintf(os.Stderr, "usage: toss %s <id...> | -a | --all\n", verb)
		return 2
	}

	sessions, err := registry.List()
	if err != nil {
		fmt.Fprintf(os.Stderr, "toss: list failed: %v\n", err)
		return 1
	}
	if len(sessions) == 0 {
		fmt.Fprintln(os.Stdout, "No active toss sessions.")
		return 0
	}

	var targets []registry.Session
	if all {
		targets = sessions
	} else {
		byPID := make(map[int]registry.Session, len(sessions))
		for _, s := range sessions {
			byPID[s.PID] = s
		}
		seen := make(map[int]bool, len(idArgs))
		for _, raw := range idArgs {
			pid, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil || pid <= 0 {
				fmt.Fprintf(os.Stderr, "toss: invalid session id %q\n", raw)
				return 2
			}
			s, ok := byPID[pid]
			if !ok {
				fmt.Fprintf(os.Stderr, "toss: no active session with id %d\n", pid)
				return 1
			}
			if !seen[pid] {
				seen[pid] = true
				targets = append(targets, s)
			}
		}
	}

	exitCode := 0
	for _, s := range targets {
		var sigErr error
		if force {
			sigErr = registry.Kill(s.PID)
		} else {
			sigErr = registry.Stop(s.PID)
		}
		if sigErr != nil {
			fmt.Fprintf(os.Stderr, "toss: failed to %s session %d (%s): %v\n",
				verb, s.PID, strings.Join(s.Command, " "), sigErr)
			exitCode = 1
			continue
		}

		if !force {
			// Wait briefly for graceful shutdown so the session file clears.
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) && registry.IsAlive(s.PID) {
				time.Sleep(50 * time.Millisecond)
			}
			if !registry.IsAlive(s.PID) {
				registry.RemoveByPID(s.PID)
			}
		}

		action := "Stopped"
		if force {
			action = "Killed"
		}
		fmt.Fprintf(os.Stdout, "%s session %d (%s)\n", action, s.PID, strings.Join(s.Command, " "))
	}
	return exitCode
}

func runJoin(args []string) int {
	fs := flag.NewFlagSet("toss join", flag.ContinueOnError)
	verbose := fs.Bool("v", false, "verbose tailcat logging")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintf(os.Stderr, "usage: toss join [-v] <tc-share-string>\n")
		return 2
	}
	addr := fs.Arg(0)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cli, conn, err := transport.Dial(ctx, addr, *verbose)
	if err != nil {
		fmt.Fprintf(os.Stderr, "toss: connect failed: %v\n", err)
		return 1
	}
	defer cli.Close()
	defer conn.Close()

	var (
		hello      proto.Hello
		restored   bool
		restore    func()
		inAltScr   bool
	)
	defer func() {
		if inAltScr {
			_, _ = os.Stdout.WriteString("\x1b[?1049l\x1b[?25h")
		}
		if restore != nil && !restored {
			restore()
		}
	}()

	// Forward stdin + resizes only after hello confirms stdin is shared.
	startInteractive := func() {
		if !hello.Share.Stdin {
			return
		}
		if term.IsTerminal(int(os.Stdin.Fd())) {
			oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
			if err == nil {
				restore = func() {
					restored = true
					_ = term.Restore(int(os.Stdin.Fd()), oldState)
				}
			}
		}
		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := os.Stdin.Read(buf)
				if n > 0 {
					if werr := proto.WriteFrame(conn, proto.MsgStdin, buf[:n]); werr != nil {
						return
					}
				}
				if err != nil {
					if err != io.EOF {
						return
					}
					return
				}
			}
		}()

		watchResize(func(w, h int) {
			_ = proto.WriteJSON(conn, proto.MsgResize, proto.Resize{Cols: w, Rows: h})
		})
	}

	for {
		frame, err := proto.ReadFrame(conn)
		if err != nil {
			if err == io.EOF {
				return 0
			}
			fmt.Fprintf(os.Stderr, "\ntoss: disconnected: %v\n", err)
			return 1
		}
		switch frame.Type {
		case proto.MsgHello:
			if err := json.Unmarshal(frame.Data, &hello); err == nil {
				if !hello.Share.Stdin {
					fmt.Fprintf(os.Stderr, "toss: connected read-only (%s)\r\n", hello.Share)
				} else {
					fmt.Fprintf(os.Stderr, "toss: connected interactive (%s)\r\n", hello.Share)
					startInteractive()
				}
			}
		case proto.MsgSnapshot:
			var snap proto.Snapshot
			if json.Unmarshal(frame.Data, &snap) == nil {
				var b strings.Builder
				if snap.AltScreen {
					inAltScr = true
					b.WriteString("\x1b[?1049h")
				}
				b.WriteString("\x1b[2J\x1b[H")
				if snap.ANSI != "" {
					normalized := strings.ReplaceAll(strings.ReplaceAll(snap.ANSI, "\r\n", "\n"), "\n", "\r\n")
					b.WriteString("\x1b[?7l")
					b.WriteString(normalized)
					b.WriteString("\x1b[?7h")
				}
				fmt.Fprintf(&b, "\x1b[%d;%dH", snap.CursorY+1, snap.CursorX+1)
				if snap.CursorHid {
					b.WriteString("\x1b[?25l")
				} else {
					b.WriteString("\x1b[?25h")
				}
				if snap.ModesANSI != "" {
					b.WriteString(snap.ModesANSI)
				}
				_, _ = os.Stdout.WriteString(b.String())
			}
		case proto.MsgStdout:
			_, _ = os.Stdout.Write(frame.Data)
		case proto.MsgStderr:
			_, _ = os.Stderr.Write(frame.Data)
		case proto.MsgExit:
			var ex proto.Exit
			_ = json.Unmarshal(frame.Data, &ex)
			return ex.Code
		}
	}
}
