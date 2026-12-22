package transport

import (
	"context"
	"net"

	"github.com/tailscale/tailcat"
)

// Client wraps a tailcat.Client to dial a toss host.
type Client struct {
	cli *tailcat.Client
}

// Dial connects to a toss host using its tailcat share string.
func Dial(ctx context.Context, addr string, verbose bool) (*Client, net.Conn, error) {
	cleaned := CleanAddr(addr)
	cli := tailcat.NewClient(tailcat.Addr(cleaned))
	if !verbose {
		cli.Logf = func(string, ...any) {}
	}
	conn, err := cli.DialTCPPort(ctx, Port)
	if err != nil {
		_ = cli.Close()
		return nil, nil, err
	}
	return &Client{cli: cli}, conn, nil
}

// Close shuts down the underlying tailcat client.
func (c *Client) Close() error {
	if c.cli == nil {
		return nil
	}
	return c.cli.Close()
}
