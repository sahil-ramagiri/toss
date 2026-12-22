package runner

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"

	"charm.land/cvt"
	"github.com/charmbracelet/x/ansi"
	"github.com/sahil-ramagiri/toss/internal/proto"
)

// trackedDECModes are DEC private modes restored for late-joining viewers.
var trackedDECModes = []ansi.DECMode{
	ansi.ModeCursorKeys,
	ansi.ModeNumericKeypad,
	ansi.ModeMouseX10,
	ansi.ModeMouseNormal,
	ansi.ModeMouseHighlight,
	ansi.ModeMouseButtonEvent,
	ansi.ModeMouseAnyEvent,
	ansi.ModeFocusEvent,
	ansi.ModeMouseExtSgr,
	ansi.ModeBracketedPaste,
}

// Hub tracks the live terminal state using charm.land/cvt and fans out frames
// to all connected viewers while enforcing ShareSet permissions.
type Hub struct {
	mu      sync.Mutex
	emu     *cvt.SafeEmulator
	hello   proto.Hello
	viewers map[*viewer]struct{}
	closed  bool

	modesMu     sync.Mutex
	activeModes map[ansi.DECMode]bool

	onInput  func([]byte)
	onResize func(cols, rows int)
}

type viewer struct {
	conn net.Conn
	wmu  sync.Mutex
}

func (v *viewer) send(typ proto.MsgType, data []byte) error {
	v.wmu.Lock()
	defer v.wmu.Unlock()
	return proto.WriteFrame(v.conn, typ, data)
}

func (v *viewer) sendJSON(typ proto.MsgType, val any) error {
	v.wmu.Lock()
	defer v.wmu.Unlock()
	return proto.WriteJSON(v.conn, typ, val)
}

// NewHub constructs a Hub backed by a thread-safe charm.land/cvt emulator.
func NewHub(hello proto.Hello, onInput func([]byte), onResize func(cols, rows int)) *Hub {
	cols, rows := hello.Cols, hello.Rows
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	hello.Version = 1
	hello.Cols = cols
	hello.Rows = rows

	emu := cvt.NewSafeEmulator(cols, rows)
	h := &Hub{
		emu:         emu,
		hello:       hello,
		viewers:     make(map[*viewer]struct{}),
		activeModes: make(map[ansi.DECMode]bool),
		onInput:     onInput,
		onResize:    onResize,
	}
	emu.SetCallbacks(cvt.Callbacks{
		EnableMode: func(m ansi.Mode) {
			if dm, ok := m.(ansi.DECMode); ok {
				h.modesMu.Lock()
				h.activeModes[dm] = true
				h.modesMu.Unlock()
			}
		},
		DisableMode: func(m ansi.Mode) {
			if dm, ok := m.(ansi.DECMode); ok {
				h.modesMu.Lock()
				delete(h.activeModes, dm)
				h.modesMu.Unlock()
			}
		},
	})
	// Always drain terminal query replies (DSR, DA, OSC, Kitty) so emu.Write
	// never blocks while holding h.mu.
	go func() {
		_, _ = io.Copy(io.Discard, emu)
	}()

	return h
}

func (h *Hub) modesANSI() string {
	h.modesMu.Lock()
	defer h.modesMu.Unlock()
	var b strings.Builder
	for _, dm := range trackedDECModes {
		if h.activeModes[dm] {
			fmt.Fprintf(&b, "\x1b[?%dh", dm.Mode())
		}
	}
	return b.String()
}

func (h *Hub) snapshotLocked() proto.Snapshot {
	pos := h.emu.CursorPosition()
	return proto.Snapshot{
		Cols:      h.hello.Cols,
		Rows:      h.hello.Rows,
		AltScreen: h.emu.IsAltScreen(),
		CursorX:   pos.X,
		CursorY:   pos.Y,
		CursorHid: h.emu.CursorHidden(),
		ANSI:      h.emu.Render(),
		ModesANSI: h.modesANSI(),
	}
}

// Snapshot returns the current rendered screen state from cvt.
func (h *Hub) Snapshot() proto.Snapshot {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.snapshotLocked()
}

// ViewerCount returns the number of currently connected viewers.
func (h *Hub) ViewerCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.viewers)
}

// WriteStdout records stdout in the virtual terminal (if shared) and broadcasts it.
func (h *Hub) WriteStdout(p []byte) {
	if len(p) == 0 {
		return
	}
	cp := append([]byte(nil), p...)
	h.mu.Lock()
	share := h.hello.Share.Stdout
	if share {
		_, _ = h.emu.Write(cp)
	}
	targets := h.viewerListLocked()
	h.mu.Unlock()

	if !share {
		return
	}
	for _, v := range targets {
		if err := v.send(proto.MsgStdout, cp); err != nil {
			h.removeViewer(v)
		}
	}
}

// WriteStderr records stderr in the virtual terminal (if shared) and broadcasts it.
func (h *Hub) WriteStderr(p []byte) {
	if len(p) == 0 {
		return
	}
	cp := append([]byte(nil), p...)
	h.mu.Lock()
	share := h.hello.Share.Stderr
	if share {
		_, _ = h.emu.Write(cp)
	}
	targets := h.viewerListLocked()
	h.mu.Unlock()

	if !share {
		return
	}
	for _, v := range targets {
		if err := v.send(proto.MsgStderr, cp); err != nil {
			h.removeViewer(v)
		}
	}
}

// Resize updates the virtual terminal dimensions and broadcasts MsgResize.
func (h *Hub) Resize(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	h.mu.Lock()
	h.hello.Cols = cols
	h.hello.Rows = rows
	h.emu.Resize(cols, rows)
	targets := h.viewerListLocked()
	h.mu.Unlock()

	payload, _ := json.Marshal(proto.Resize{Cols: cols, Rows: rows})
	for _, v := range targets {
		if err := v.send(proto.MsgResize, payload); err != nil {
			h.removeViewer(v)
		}
	}
}

// BroadcastExit notifies all connected viewers that the process exited.
func (h *Hub) BroadcastExit(code int) {
	h.mu.Lock()
	targets := h.viewerListLocked()
	h.mu.Unlock()

	payload, _ := json.Marshal(proto.Exit{Code: code})
	for _, v := range targets {
		_ = v.send(proto.MsgExit, payload)
	}
}

// HandleConn registers a viewer, sends hello + cvt snapshot, and pumps incoming frames.
func (h *Hub) HandleConn(conn net.Conn) {
	v := &viewer{conn: conn}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = conn.Close()
		return
	}
	hello := h.hello
	var snap proto.Snapshot
	hasSnap := hello.Share.Stdout || hello.Share.Stderr
	if hasSnap {
		snap = h.snapshotLocked()
	}
	h.viewers[v] = struct{}{}
	h.mu.Unlock()

	defer h.removeViewer(v)

	if err := v.sendJSON(proto.MsgHello, hello); err != nil {
		return
	}
	if hasSnap {
		if err := v.sendJSON(proto.MsgSnapshot, snap); err != nil {
			return
		}
	}

	for {
		frame, err := proto.ReadFrame(conn)
		if err != nil {
			if err != io.EOF {
				return
			}
			return
		}
		switch frame.Type {
		case proto.MsgStdin:
			if hello.Share.Stdin && h.onInput != nil && len(frame.Data) > 0 {
				h.onInput(frame.Data)
			}
		case proto.MsgResize:
			if hello.Share.Stdin && h.onResize != nil {
				var r proto.Resize
				if json.Unmarshal(frame.Data, &r) == nil && r.Cols > 0 && r.Rows > 0 {
					h.Resize(r.Cols, r.Rows)
					h.onResize(r.Cols, r.Rows)
				}
			}
		}
	}
}

// Close disconnects all viewers and releases the virtual terminal emulator.
func (h *Hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	targets := h.viewerListLocked()
	h.viewers = make(map[*viewer]struct{})
	h.mu.Unlock()

	for _, v := range targets {
		_ = v.conn.Close()
	}
	_ = h.emu.Close()
}

func (h *Hub) viewerListLocked() []*viewer {
	out := make([]*viewer, 0, len(h.viewers))
	for v := range h.viewers {
		out = append(out, v)
	}
	return out
}

func (h *Hub) removeViewer(v *viewer) {
	h.mu.Lock()
	_, ok := h.viewers[v]
	if ok {
		delete(h.viewers, v)
	}
	h.mu.Unlock()
	if ok {
		_ = v.conn.Close()
	}
}
