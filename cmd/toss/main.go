package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/sahil-ramagiri/toss/internal/proto"
	"github.com/sahil-ramagiri/toss/internal/runner"
	"github.com/sahil-ramagiri/toss/internal/transport"
	"golang.org/x/term"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "join" {
		os.Exit(runJoin(os.Args[2:]))
	}
	os.Exit(runShare(os.Args[1:]))
}

func usage() {
	fmt.Fprintf(os.Stderr, `toss — share any CLI, REPL, TUI, or coding agent over tailcat

Usage:
  toss [flags] -- <command> [args...]
  toss join [flags] <tc-share-string>

Share flags:
  --share string    Comma-separated streams: stdout,stderr,stdin,all (default "stdout,stderr")
  -i                Shorthand to also share stdin (enables two-way interactive mode)
  --mode string     Execution mode: pty or pipe (default "pty")
  --web-url string  Optional base URL of your static toss viewer (appends #<tc-addr>)
  -v                Verbose tailcat logging

Examples:
  toss --share=stdout,stderr -- python3
  toss -i -- claude
  toss --share=stdin,stdout,stderr -- nvim
  toss --mode=pipe --share=stderr -- my-server
  toss join tc...
`)
}

func runShare(args []string) int {
	fs := flag.NewFlagSet("toss", flag.ContinueOnError)
	fs.Usage = usage
	shareSpec := fs.String("share", "stdout,stderr", "streams to share (stdout,stderr,stdin,all)")
	interactive := fs.Bool("i", false, "include stdin (two-way interactive mode)")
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
	fmt.Fprintf(os.Stderr, "\ntoss sharing: %s (mode=%s, share=%s)\n", strings.Join(cmdArgs, " "), *mode, share)
	fmt.Fprintf(os.Stderr, "  cli:  toss join %s\n", addr)
	if *webURL != "" {
		base := strings.TrimRight(*webURL, "/")
		fmt.Fprintf(os.Stderr, "  web:  %s/#%s\n", base, addr)
	} else {
		fmt.Fprintf(os.Stderr, "  addr: %s\n", addr)
	}
	fmt.Fprintln(os.Stderr)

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
		hello    proto.Hello
		restored bool
		restore  func()
	)
	defer func() {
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

		winch := make(chan os.Signal, 1)
		signal.Notify(winch, syscall.SIGWINCH)
		go func() {
			for range winch {
				if w, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 && h > 0 {
					_ = proto.WriteJSON(conn, proto.MsgResize, proto.Resize{Cols: w, Rows: h})
				}
			}
		}()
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
			if json.Unmarshal(frame.Data, &snap) == nil && snap.ANSI != "" {
				// Clear screen and draw the cvt snapshot cleanly.
				_, _ = os.Stdout.WriteString("\x1b[2J\x1b[H" + snap.ANSI)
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
