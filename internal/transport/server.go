//go:build !js

package transport

import (
	"context"
	"net"

	"github.com/tailscale/tailcat"
)

// Server wraps a tailcat.Server listening on toss's virtual TCP port.
type Server struct {
	srv      *tailcat.Server
	listener net.Listener
}

// Listen starts a tailcat server and returns a net.Listener for incoming viewers.
func Listen(ctx context.Context, verbose bool) (*Server, error) {
	srv := &tailcat.Server{}
	if !verbose {
		srv.Logf = func(string, ...any) {}
	}
	ln, err := srv.Listen(ctx, "tcp", ListenAddr())
	if err != nil {
		_ = srv.Close()
		return nil, err
	}
	return &Server{srv: srv, listener: ln}, nil
}

// Addr returns the tailcat share string (starting with tc...).
func (s *Server) Addr() string {
	return string(s.srv.TailcatAddr())
}

// Accept waits for and returns the next viewer connection.
func (s *Server) Accept() (net.Conn, error) {
	return s.listener.Accept()
}

// Close stops the listener and shuts down the tailcat server.
func (s *Server) Close() error {
	var err error
	if s.listener != nil {
		err = s.listener.Close()
	}
	if s.srv != nil {
		if cerr := s.srv.Close(); err == nil {
			err = cerr
		}
	}
	return err
}
