package proto

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestParseShareSet(t *testing.T) {
	tests := []struct {
		in      string
		want    ShareSet
		wantErr bool
	}{
		{"stdout", ShareSet{Stdout: true}, false},
		{"stdout,stderr", ShareSet{Stdout: true, Stderr: true}, false},
		{" stdin , stdout , stderr ", ShareSet{Stdin: true, Stdout: true, Stderr: true}, false},
		{"all", ShareSet{Stdin: true, Stdout: true, Stderr: true}, false},
		{"", ShareSet{}, true},
		{"stdout,bogus", ShareSet{}, true},
		{",,,", ShareSet{}, true},
	}

	for _, tc := range tests {
		got, err := ParseShareSet(tc.in)
		if (err != nil) != tc.wantErr {
			t.Fatalf("ParseShareSet(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
		}
		if err == nil && got != tc.want {
			t.Fatalf("ParseShareSet(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	hello := Hello{
		Version: 1,
		Mode:    "pty",
		Command: []string{"python3"},
		Cols:    120,
		Rows:    36,
		Share:   ShareSet{Stdout: true, Stderr: true, Stdin: true},
	}
	if err := WriteJSON(&buf, MsgHello, hello); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	if err := WriteFrame(&buf, MsgStdout, []byte("hello world\r\n")); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	if err := WriteFrame(&buf, MsgExit, nil); err != nil {
		t.Fatalf("WriteFrame empty: %v", err)
	}

	f1, err := ReadFrame(&buf)
	if err != nil {
		t.Fatalf("ReadFrame 1: %v", err)
	}
	if f1.Type != MsgHello {
		t.Fatalf("got type %d, want %d", f1.Type, MsgHello)
	}
	var gotHello Hello
	if err := json.Unmarshal(f1.Data, &gotHello); err != nil {
		t.Fatalf("Unmarshal hello: %v", err)
	}
	if gotHello.Cols != 120 || gotHello.Rows != 36 || !gotHello.Share.Stdin {
		t.Fatalf("unexpected hello: %+v", gotHello)
	}

	f2, err := ReadFrame(&buf)
	if err != nil {
		t.Fatalf("ReadFrame 2: %v", err)
	}
	if f2.Type != MsgStdout || string(f2.Data) != "hello world\r\n" {
		t.Fatalf("unexpected frame 2: %+v", f2)
	}

	f3, err := ReadFrame(&buf)
	if err != nil {
		t.Fatalf("ReadFrame 3: %v", err)
	}
	if f3.Type != MsgExit || len(f3.Data) != 0 {
		t.Fatalf("unexpected frame 3: %+v", f3)
	}
}
