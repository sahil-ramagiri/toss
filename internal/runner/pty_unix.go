//go:build !windows

package runner

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/creack/pty"
	"github.com/sahil-ramagiri/toss/internal/proto"
	"golang.org/x/term"
)

func startPTY(cmd *exec.Cmd, hello proto.Hello, opts Options) (*Session, error) {
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{
		Cols: uint16(hello.Cols),
		Rows: uint16(hello.Rows),
	})
	if err != nil {
		return nil, err
	}

	hub := NewHub(
		hello,
		func(b []byte) { _, _ = ptmx.Write(b) },
		func(cols, rows int) {
			_ = pty.Setsize(ptmx, &pty.Winsize{
				Cols: uint16(cols),
				Rows: uint16(rows),
			})
		},
	)

	// Put local stdin into raw mode if it's a real TTY.
	var restoreTerm func()
	if inFile, ok := opts.Stdin.(*os.File); ok && term.IsTerminal(int(inFile.Fd())) {
		oldState, err := term.MakeRaw(int(inFile.Fd()))
		if err == nil {
			restoreTerm = func() {
				_ = term.Restore(int(inFile.Fd()), oldState)
			}
		}
	}

	// Track local terminal resizes via SIGWINCH.
	winchCh := make(chan os.Signal, 1)
	if outFile, ok := opts.Stdout.(*os.File); ok && term.IsTerminal(int(outFile.Fd())) {
		signal.Notify(winchCh, syscall.SIGWINCH)
		go func() {
			for range winchCh {
				if w, h, err := term.GetSize(int(outFile.Fd())); err == nil && w > 0 && h > 0 {
					_ = pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)})
					hub.Resize(w, h)
				}
			}
		}()
	}

	// Forward local stdin -> PTY.
	go func() {
		_, _ = io.Copy(ptmx, opts.Stdin)
	}()

	// Copy PTY -> local stdout + hub (with cvt).
	outDone := make(chan struct{})
	go func() {
		defer close(outDone)
		buf := make([]byte, 32*1024)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				chunk := buf[:n]
				_, _ = opts.Stdout.Write(chunk)
				hub.WriteStdout(chunk)
			}
			if err != nil {
				break
			}
		}
	}()

	s := &Session{Hub: hub, cmd: cmd, mode: "pty"}
	go func() {
		<-outDone
		signal.Stop(winchCh)
		close(winchCh)
		_ = ptmx.Close()
		if restoreTerm != nil {
			restoreTerm()
		}
	}()
	return s, nil
}
