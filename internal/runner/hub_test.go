package runner

import (
	"bytes"
	"encoding/json"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sahil-ramagiri/toss/internal/proto"
)

func TestHubLateJoinSnapshotAndACLs(t *testing.T) {
	var (
		inMu     sync.Mutex
		gotInput bytes.Buffer
	)

	hub := NewHub(proto.Hello{
		Mode:    "pty",
		Command: []string{"python3"},
		Cols:    80,
		Rows:    24,
		Share:   proto.ShareSet{Stdout: true, Stderr: false, Stdin: false},
	}, func(b []byte) {
		inMu.Lock()
		gotInput.Write(b)
		inMu.Unlock()
	}, nil)
	defer hub.Close()

	// Write before viewer connects: late-join snapshot must contain it.
	hub.WriteStdout([]byte("\x1b[1;32mReady>\x1b[m "))
	// Stderr is NOT shared, so it must not leak into snapshot.
	hub.WriteStderr([]byte("SECRET_STDERR\n"))

	c1, c2 := net.Pipe()
	defer c1.Close()
	go hub.HandleConn(c2)

	// 1. Hello
	f, err := proto.ReadFrame(c1)
	if err != nil || f.Type != proto.MsgHello {
		t.Fatalf("expected hello frame, got type=%v err=%v", f.Type, err)
	}
	var hello proto.Hello
	if err := json.Unmarshal(f.Data, &hello); err != nil {
		t.Fatalf("unmarshal hello: %v", err)
	}
	if hello.Share.Stdin || hello.Share.Stderr || !hello.Share.Stdout {
		t.Fatalf("unexpected share set: %+v", hello.Share)
	}

	// 2. Snapshot from charm.land/cvt
	f, err = proto.ReadFrame(c1)
	if err != nil || f.Type != proto.MsgSnapshot {
		t.Fatalf("expected snapshot frame, got type=%v err=%v", f.Type, err)
	}
	var snap proto.Snapshot
	if err := json.Unmarshal(f.Data, &snap); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if !strings.Contains(snap.ANSI, "Ready>") {
		t.Fatalf("snapshot missing prior output: %q", snap.ANSI)
	}
	if strings.Contains(snap.ANSI, "SECRET_STDERR") {
		t.Fatalf("snapshot leaked unshared stderr: %q", snap.ANSI)
	}

	// 3. Attempting to send stdin on read-only share must be dropped.
	if err := proto.WriteFrame(c1, proto.MsgStdin, []byte("rm -rf /\n")); err != nil {
		t.Fatalf("write stdin: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	inMu.Lock()
	if gotInput.Len() != 0 {
		t.Fatalf("read-only hub accepted stdin: %q", gotInput.String())
	}
	inMu.Unlock()

	// 4. Live stdout frame should arrive.
	go hub.WriteStdout([]byte("live-line\r\n"))
	f, err = proto.ReadFrame(c1)
	if err != nil || f.Type != proto.MsgStdout || string(f.Data) != "live-line\r\n" {
		t.Fatalf("expected live stdout frame, got type=%v data=%q err=%v", f.Type, string(f.Data), err)
	}
}

func TestHubTwoWayStdinAllowed(t *testing.T) {
	gotCh := make(chan string, 1)
	hub := NewHub(proto.Hello{
		Mode:    "pipe",
		Command: []string{"cat"},
		Cols:    80,
		Rows:    24,
		Share:   proto.ShareSet{Stdout: true, Stderr: true, Stdin: true},
	}, func(b []byte) {
		gotCh <- string(b)
	}, nil)
	defer hub.Close()

	c1, c2 := net.Pipe()
	defer c1.Close()
	go hub.HandleConn(c2)

	// Drain hello + snapshot.
	_, _ = proto.ReadFrame(c1)
	_, _ = proto.ReadFrame(c1)

	if err := proto.WriteFrame(c1, proto.MsgStdin, []byte("ping\n")); err != nil {
		t.Fatalf("write stdin: %v", err)
	}

	select {
	case got := <-gotCh:
		if got != "ping\n" {
			t.Fatalf("got stdin %q, want %q", got, "ping\n")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for stdin callback")
	}
}

func TestHubDoesNotDeadlockOnTerminalQueries(t *testing.T) {
	hub := NewHub(proto.Hello{
		Mode:    "pty",
		Command: []string{"opencode"},
		Cols:    80,
		Rows:    24,
		Share:   proto.ShareSet{Stdout: true, Stderr: true, Stdin: true},
	}, nil, nil)
	defer hub.Close()

	// Send many device-status/capability queries that cause cvt to emit replies.
	for i := 0; i < 64; i++ {
		hub.WriteStdout([]byte("\x1b[6n\x1b[c\x1b[>c\x1b_Gi=31337,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"))
	}
	snap := hub.Snapshot()
	if snap.Cols != 80 || snap.Rows != 24 {
		t.Fatalf("unexpected snapshot dims: %dx%d", snap.Cols, snap.Rows)
	}
}

func TestHubSnapshotPreservesCursorAndModes(t *testing.T) {
	hub := NewHub(proto.Hello{
		Mode:    "pty",
		Command: []string{"python3"},
		Cols:    80,
		Rows:    24,
		Share:   proto.ShareSet{Stdout: true, Stderr: true, Stdin: true},
	}, nil, nil)
	defer hub.Close()

	// Simulate Python pyrepl startup: 2 banner lines, enable bracketed paste
	// (?2004h) and application cursor keys (?1h), then print ">>> ".
	hub.WriteStdout([]byte("Python 3.15\r\nType help.\r\n\x1b[?2004h\x1b[?1h>>> "))

	snap := hub.Snapshot()
	if snap.CursorX != 4 || snap.CursorY != 2 {
		t.Fatalf("cursor = (%d,%d), want (4,2)", snap.CursorX, snap.CursorY)
	}
	if !strings.Contains(snap.ModesANSI, "\x1b[?1h") {
		t.Fatalf("ModesANSI missing ?1h: %q", snap.ModesANSI)
	}
	if !strings.Contains(snap.ModesANSI, "\x1b[?2004h") {
		t.Fatalf("ModesANSI missing ?2004h: %q", snap.ModesANSI)
	}

	// Disabling bracketed paste should remove it from subsequent snapshots.
	hub.WriteStdout([]byte("\x1b[?2004l"))
	snap = hub.Snapshot()
	if strings.Contains(snap.ModesANSI, "\x1b[?2004h") {
		t.Fatalf("ModesANSI still contains disabled ?2004h: %q", snap.ModesANSI)
	}
}
