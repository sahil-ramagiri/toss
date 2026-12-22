package runner

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sahil-ramagiri/toss/internal/proto"
)

func TestStartPipeModeSeparatesStreams(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var stdout, stderr bytes.Buffer
	sess, err := Start(ctx, Options{
		Command: []string{"sh", "-c", "echo out-msg; echo err-msg >&2"},
		Mode:    "pipe",
		Share:   proto.ShareSet{Stdout: true, Stderr: true},
		Stdin:   strings.NewReader(""),
		Stdout:  &stdout,
		Stderr:  &stderr,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sess.Hub.Close()

	code := sess.Wait()
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "out-msg") {
		t.Fatalf("stdout missing out-msg: %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "err-msg") {
		t.Fatalf("stderr missing err-msg: %q", stderr.String())
	}
}

func TestStartPTYModeCapturesSnapshot(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var stdout bytes.Buffer
	sess, err := Start(ctx, Options{
		Command: []string{"sh", "-c", "printf '\\033[1;36mHELLO_PTY\\033[0m\\r\\n'"},
		Mode:    "pty",
		Share:   proto.ShareSet{Stdout: true, Stderr: true},
		Stdin:   strings.NewReader(""),
		Stdout:  &stdout,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sess.Hub.Close()

	code := sess.Wait()
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	time.Sleep(50 * time.Millisecond)

	snap := sess.Hub.Snapshot()
	if !strings.Contains(snap.ANSI, "HELLO_PTY") {
		t.Fatalf("expected cvt snapshot to contain HELLO_PTY, got %q", snap.ANSI)
	}
}
