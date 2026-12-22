//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"syscall/js"
	"time"

	"github.com/sahil-ramagiri/toss/internal/proto"
	"github.com/sahil-ramagiri/toss/internal/transport"
	"github.com/tailscale/tailcat"
)

type session struct {
	mu     sync.Mutex
	conn   net.Conn
	rawCli *tailcat.Client
	cancel context.CancelFunc
	closed bool
}

func (s *session) writeFrame(typ proto.MsgType, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.conn == nil {
		return io.ErrClosedPipe
	}
	return proto.WriteFrame(s.conn, typ, data)
}

func (s *session) close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	cancel := s.cancel
	conn := s.conn
	cli := s.rawCli
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}
	if cli != nil {
		_ = cli.Close()
	}
}

func callIfFn(obj js.Value, name string, args ...any) {
	fn := obj.Get(name)
	if fn.Type() == js.TypeFunction {
		fn.Invoke(args...)
	}
}

func bytesToJS(b []byte) js.Value {
	arr := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(arr, b)
	return arr
}

func main() {
	js.Global().Set("tossConnect", js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) < 2 {
			return js.ValueOf(map[string]any{"error": "usage: tossConnect(addr, callbacks)"})
		}
		addr := args[0].String()
		cb := args[1]

		ctx, cancel := context.WithCancel(context.Background())
		sess := &session{cancel: cancel}

		go func() {
			logf := func(format string, a ...any) {
				msg := fmt.Sprintf(format, a...)
				log.Printf("[toss-wasm] %s", msg)
			}
			callIfFn(cb, "onStatus", "Opening DERP WebSocket...")

			cleaned := transport.CleanAddr(addr)
			cl := &tailcat.Client{
				Server: tailcat.Addr(cleaned),
				Logf:   logf,
			}

			dialCtx, dialCancel := context.WithTimeout(ctx, 60*time.Second)
			defer dialCancel()

			// Retry meow/meowed handshake until browser DERP WebSocket is up
			// (mirrors tailcat's own web/main_js.go).
			for attempt := 1; ; attempt++ {
				callIfFn(cb, "onStatus", fmt.Sprintf("Waiting for DERP handshake (attempt %d)...", attempt))
				pctx, pcancel := context.WithTimeout(dialCtx, 5*time.Second)
				_, err := cl.Ping(pctx)
				pcancel()
				if err == nil {
					break
				}
				if ctx.Err() != nil {
					_ = cl.Close()
					return
				}
				if dialCtx.Err() != nil {
					_ = cl.Close()
					callIfFn(cb, "onError", fmt.Sprintf("DERP handshake timed out: %v", err))
					return
				}
			}

			callIfFn(cb, "onStatus", "DERP ready, opening toss stream...")
			conn, err := cl.DialTCPPort(dialCtx, transport.Port)
			if err != nil {
				_ = cl.Close()
				callIfFn(cb, "onError", fmt.Sprintf("DialTCPPort failed: %v", err))
				return
			}
			sess.mu.Lock()
			if sess.closed {
				sess.mu.Unlock()
				_ = conn.Close()
				_ = cl.Close()
				return
			}
			sess.rawCli = cl
			sess.conn = conn
			sess.mu.Unlock()

			defer func() {
				sess.close()
				callIfFn(cb, "onClose")
			}()

			for {
				frame, err := proto.ReadFrame(conn)
				if err != nil {
					if err != io.EOF {
						callIfFn(cb, "onError", fmt.Sprintf("stream closed: %v", err))
					}
					return
				}
				switch frame.Type {
				case proto.MsgHello:
					callIfFn(cb, "onHello", string(frame.Data))
				case proto.MsgSnapshot:
					callIfFn(cb, "onSnapshot", string(frame.Data))
				case proto.MsgStdout:
					callIfFn(cb, "onStdout", bytesToJS(frame.Data))
				case proto.MsgStderr:
					callIfFn(cb, "onStderr", bytesToJS(frame.Data))
				case proto.MsgResize:
					callIfFn(cb, "onResize", string(frame.Data))
				case proto.MsgExit:
					var ex proto.Exit
					_ = json.Unmarshal(frame.Data, &ex)
					callIfFn(cb, "onExit", ex.Code)
					return
				}
			}
		}()

		handle := js.ValueOf(map[string]any{
			"sendStdin": js.FuncOf(func(this js.Value, args []js.Value) any {
				if len(args) < 1 {
					return nil
				}
				data := []byte(args[0].String())
				go func() {
					_ = sess.writeFrame(proto.MsgStdin, data)
				}()
				return nil
			}),
			"sendResize": js.FuncOf(func(this js.Value, args []js.Value) any {
				if len(args) < 2 {
					return nil
				}
				b, _ := json.Marshal(proto.Resize{Cols: args[0].Int(), Rows: args[1].Int()})
				go func() {
					_ = sess.writeFrame(proto.MsgResize, b)
				}()
				return nil
			}),
			"close": js.FuncOf(func(this js.Value, args []js.Value) any {
				go sess.close()
				return nil
			}),
		})
		return handle
	}))

	// Keep the Go WASM runtime alive.
	select {}
}
