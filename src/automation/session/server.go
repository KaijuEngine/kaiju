package session

import (
	"context"
	"errors"
	"kaijuengine.com/automation/mcp"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Listen only exposes a server on the IPv4 loopback interface.
func Listen(ctx context.Context, port int, token string, h mcp.Handler) (*http.Server, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("KAIJU_MCP_TOKEN is required for HTTP")
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Addr: ln.Addr().String(), Handler: mcp.HTTPHandler(token, h), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() {
		done := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				srv.Close()
			case <-done:
			}
		}()
		defer close(done)
		srv.Serve(ln)
	}()
	return srv, nil
}
