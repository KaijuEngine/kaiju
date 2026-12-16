package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
)

// ServeStdio preserves script ordering and reads cancellation notifications
// even while a long-running script is executing. EOF drains accepted calls.
// The caller owns the streams and should close r to release a blocked Read.
func ServeStdio(ctx context.Context, r io.Reader, w io.Writer, h Handler) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	type incoming struct {
		request
		parseError response
	}
	input := make(chan incoming)
	done := make(chan error, 1)
	go func() {
		s := bufio.NewScanner(r)
		s.Buffer(nil, maxRequest)
		for s.Scan() {
			req, invalid := parse(s.Bytes())
			select {
			case input <- incoming{req, invalid}:
			case <-ctx.Done():
				return
			}
		}
		done <- s.Err()
		close(input)
	}()

	type call struct {
		request
		ctx    context.Context
		cancel context.CancelFunc
	}
	const maxCalls = 32
	var queue []call
	pending := map[string]context.CancelFunc{}
	results := make(chan response, 1)
	out := json.NewEncoder(w)
	running := false
	initialized := false
	for input != nil || len(queue) > 0 {
		if len(queue) > 0 && !running {
			running = true
			go func(c call) { results <- dispatch(c.ctx, c.request, h) }(queue[0])
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case res := <-results:
			current := queue[0]
			running = false
			queue[0] = call{}
			queue = queue[1:]
			delete(pending, string(current.ID))
			cancelled := current.ctx.Err() != nil
			current.cancel()
			if !cancelled {
				if err := out.Encode(res); err != nil {
					return err
				}
			}
		case msg, ok := <-input:
			if !ok {
				input = nil
				continue
			}
			res := msg.parseError
			switch {
			case res.Error != nil:
			case msg.ID == nil:
				if msg.Method == "notifications/cancelled" {
					if cancel := pending[string(msg.Params.RequestID)]; cancel != nil {
						cancel()
					}
				}
				continue
			case pending[string(msg.ID)] != nil:
				res = failure(nil, -32600, "Duplicate request id")
			case len(queue) == maxCalls:
				res = failure(msg.ID, -32603, "Too many pending requests")
			case msg.Method != "initialize" && msg.Method != "ping" && !initialized && msg.Params.Meta.Version == "":
				res = failure(msg.ID, -32600, "Expected initialize or protocol version metadata")
			default:
				if msg.Method == "initialize" && msg.Params.Meta.Version == "" {
					initialized = true
				}
				child, notify, cancel := cancellableRequest(ctx)
				pending[string(msg.ID)] = notify
				queue = append(queue, call{msg.request, child, cancel})
				continue
			}
			if err := out.Encode(res); err != nil {
				return err
			}
		}
	}
	return <-done
}
