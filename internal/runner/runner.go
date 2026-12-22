package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"

	"github.com/sahil-ramagiri/toss/internal/proto"
	"golang.org/x/term"
)

// Options configures how toss runs and shares a command.
type Options struct {
	Command []string
	Mode    string // "pty" or "pipe"
	Share   proto.ShareSet
	Cols    int
	Rows    int
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
}

// Session manages a running subprocess attached to a Hub.
type Session struct {
	Hub     *Hub
	cmd     *exec.Cmd
	mode    string
	drainWG sync.WaitGroup
}

// Start launches the configured command and wires its streams into a new Hub.
func Start(ctx context.Context, opts Options) (*Session, error) {
	if len(opts.Command) == 0 {
		return nil, errors.New("missing command to execute")
	}
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	mode := opts.Mode
	if mode == "" {
		mode = "pty"
	}

	cols, rows := opts.Cols, opts.Rows
	if cols <= 0 || rows <= 0 {
		if f, ok := opts.Stdout.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
			if w, h, err := term.GetSize(int(f.Fd())); err == nil && w > 0 && h > 0 {
				cols, rows = w, h
			}
		}
	}
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

	cmd := exec.CommandContext(ctx, opts.Command[0], opts.Command[1:]...)
	hello := proto.Hello{
		Version: 1,
		Mode:    mode,
		Command: opts.Command,
		Cols:    cols,
		Rows:    rows,
		Share:   opts.Share,
	}

	switch mode {
	case "pty":
		return startPTY(cmd, hello, opts)
	case "pipe":
		return startPipe(cmd, hello, opts)
	default:
		return nil, fmt.Errorf("unknown mode %q (expected pty or pipe)", mode)
	}
}

func startPipe(cmd *exec.Cmd, hello proto.Hello, opts Options) (*Session, error) {
	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	hub := NewHub(
		hello,
		func(b []byte) { _, _ = stdinPipe.Write(b) },
		nil,
	)

	// Forward local stdin -> process stdin pipe.
	go func() {
		_, _ = io.Copy(stdinPipe, opts.Stdin)
		_ = stdinPipe.Close()
	}()

	s := &Session{Hub: hub, cmd: cmd, mode: "pipe"}

	// Mirror stdout.
	s.drainWG.Add(1)
	go func() {
		defer s.drainWG.Done()
		buf := make([]byte, 32*1024)
		for {
			n, err := stdoutPipe.Read(buf)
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

	// Mirror stderr.
	s.drainWG.Add(1)
	go func() {
		defer s.drainWG.Done()
		buf := make([]byte, 32*1024)
		for {
			n, err := stderrPipe.Read(buf)
			if n > 0 {
				chunk := buf[:n]
				_, _ = opts.Stderr.Write(chunk)
				hub.WriteStderr(chunk)
			}
			if err != nil {
				break
			}
		}
	}()

	return s, nil
}

// Wait waits for the subprocess to exit, notifies viewers, and returns the exit code.
func (s *Session) Wait() int {
	s.drainWG.Wait()
	err := s.cmd.Wait()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			code = 1
		}
	}
	s.Hub.BroadcastExit(code)
	return code
}
