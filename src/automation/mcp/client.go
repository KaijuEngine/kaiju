package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync/atomic"
)

// Client returns a tool handler for a Kaiju localhost /mcp endpoint. Both
// sides use the 2026-07-28 request metadata and JSON replies. No separate
// session handshake or connection-specific permission state is needed.
func Client(endpoint, token string) Handler {
	client := &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	var seq atomic.Uint64
	return func(ctx context.Context, name string, args json.RawMessage) (Result, error) {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "http" || u.User != nil || !localHost(u.Host) || u.Path != "/mcp" || token == "" {
			return Result{}, errors.New("expected a local http://127.0.0.1:port/mcp endpoint and a token")
		}
		if len(args) == 0 {
			args = json.RawMessage("{}")
		}
		id := seq.Add(1)
		body, err := json.Marshal(object{
			"jsonrpc": "2.0", "id": id, "method": "tools/call",
			"params": object{
				"name": name, "arguments": args,
				"_meta": object{
					"io.modelcontextprotocol/protocolVersion":    version,
					"io.modelcontextprotocol/clientInfo":         object{"name": "kaiju", "version": "1.0.0"},
					"io.modelcontextprotocol/clientCapabilities": object{},
				},
			},
		})
		if err != nil {
			return Result{}, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return Result{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("MCP-Protocol-Version", version)
		req.Header.Set("Mcp-Method", "tools/call")
		req.Header.Set("Mcp-Name", name)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := client.Do(req)
		if err != nil {
			return Result{}, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return Result{}, fmt.Errorf("MCP endpoint returned %s", res.Status)
		}
		var reply struct {
			JSONRPC string    `json:"jsonrpc"`
			ID      uint64    `json:"id"`
			Error   *rpcError `json:"error"`
			Result  *struct {
				IsError bool `json:"isError"`
				Data    any  `json:"structuredContent"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
					Data []byte `json:"data"`
				} `json:"content"`
			} `json:"result"`
		}
		decoder := json.NewDecoder(io.LimitReader(res.Body, 128<<20))
		decoder.UseNumber()
		if err := decoder.Decode(&reply); err != nil {
			return Result{}, err
		}
		if reply.Error != nil {
			return Result{}, fmt.Errorf("MCP error %d: %s", reply.Error.Code, reply.Error.Message)
		}
		if reply.JSONRPC != "2.0" || reply.ID != id || reply.Result == nil {
			return Result{}, errors.New("invalid MCP response")
		}
		result := Result{Data: reply.Result.Data}
		for _, block := range reply.Result.Content {
			if block.Type == "text" && reply.Result.IsError {
				return Result{}, errors.New(block.Text)
			}
			if block.Type == "image" {
				result.PNG = block.Data
			}
		}
		if reply.Result.IsError {
			return Result{}, errors.New("remote tool failed")
		}
		return result, nil
	}
}
