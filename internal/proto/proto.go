package proto

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// DefaultPort is the virtual tailcat TCP port used by toss.
const DefaultPort uint16 = 7000

// MaxFrameSize bounds a single wire frame (4 MiB).
const MaxFrameSize = 4 << 20

// MsgType identifies a framed message between a toss host and a viewer.
type MsgType byte

const (
	MsgHello    MsgType = 1
	MsgSnapshot MsgType = 2
	MsgStdout   MsgType = 3
	MsgStderr   MsgType = 4
	MsgStdin    MsgType = 5
	MsgResize   MsgType = 6
	MsgExit     MsgType = 7
)

// ShareSet controls which streams are shared with remote viewers.
type ShareSet struct {
	Stdin  bool `json:"stdin"`
	Stdout bool `json:"stdout"`
	Stderr bool `json:"stderr"`
}

// ParseShareSet parses a comma-separated list like "stdout,stderr" or "stdin,stdout,stderr".
func ParseShareSet(spec string) (ShareSet, error) {
	spec = strings.TrimSpace(strings.ToLower(spec))
	if spec == "" {
		return ShareSet{}, errors.New("share spec cannot be empty (use stdout, stderr, stdin)")
	}
	var s ShareSet
	for _, part := range strings.Split(spec, ",") {
		switch strings.TrimSpace(part) {
		case "stdin":
			s.Stdin = true
		case "stdout":
			s.Stdout = true
		case "stderr":
			s.Stderr = true
		case "all":
			s.Stdin, s.Stdout, s.Stderr = true, true, true
		case "":
			continue
		default:
			return ShareSet{}, fmt.Errorf("unknown stream %q (expected stdin, stdout, stderr, or all)", part)
		}
	}
	if !s.Stdin && !s.Stdout && !s.Stderr {
		return ShareSet{}, errors.New("at least one stream must be shared")
	}
	return s, nil
}

// String formats a ShareSet as a stable comma-separated string.
func (s ShareSet) String() string {
	var parts []string
	if s.Stdout {
		parts = append(parts, "stdout")
	}
	if s.Stderr {
		parts = append(parts, "stderr")
	}
	if s.Stdin {
		parts = append(parts, "stdin")
	}
	return strings.Join(parts, ",")
}

// Hello is sent by the host immediately after a viewer connects.
type Hello struct {
	Version int      `json:"version"`
	Mode    string   `json:"mode"` // "pty" or "pipe"
	Command []string `json:"command"`
	Cols    int      `json:"cols"`
	Rows    int      `json:"rows"`
	Share   ShareSet `json:"share"`
}

// Snapshot carries a rendered ANSI state from charm.land/cvt for late-joiners.
type Snapshot struct {
	Cols      int    `json:"cols"`
	Rows      int    `json:"rows"`
	AltScreen bool   `json:"altScreen"`
	CursorX   int    `json:"cursorX"`
	CursorY   int    `json:"cursorY"`
	CursorHid bool   `json:"cursorHidden"`
	ANSI      string `json:"ansi"`
	ModesANSI string `json:"modesAnsi,omitempty"`
}

// Resize reports terminal dimensions.
type Resize struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

// Exit reports process exit code.
type Exit struct {
	Code int `json:"code"`
}

// Frame is a decoded wire message.
type Frame struct {
	Type MsgType
	Data []byte
}

// WriteFrame writes a single framed message: [1 byte type][4 byte big-endian length][payload].
func WriteFrame(w io.Writer, typ MsgType, data []byte) error {
	if len(data) > MaxFrameSize {
		return fmt.Errorf("frame payload too large: %d > %d", len(data), MaxFrameSize)
	}
	var hdr [5]byte
	hdr[0] = byte(typ)
	binary.BigEndian.PutUint32(hdr[1:5], uint32(len(data)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(data) > 0 {
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	return nil
}

// WriteJSON marshals v as JSON and writes it as a framed message.
func WriteJSON(w io.Writer, typ MsgType, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return WriteFrame(w, typ, b)
}

// ReadFrame reads a single framed message from r.
func ReadFrame(r io.Reader) (Frame, error) {
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return Frame{}, err
	}
	n := binary.BigEndian.Uint32(hdr[1:5])
	if n > MaxFrameSize {
		return Frame{}, fmt.Errorf("frame payload too large: %d > %d", n, MaxFrameSize)
	}
	var data []byte
	if n > 0 {
		data = make([]byte, n)
		if _, err := io.ReadFull(r, data); err != nil {
			return Frame{}, err
		}
	}
	return Frame{
		Type: MsgType(hdr[0]),
		Data: data,
	}, nil
}
