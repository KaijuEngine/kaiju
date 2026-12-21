package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	initMessage     = `{"jsonrpc":"2.0","method":"initialize","id":0,"params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
	readyMessage    = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	listMessage     = `{"jsonrpc":"2.0","method":"tools/list","id":1}`
	execMessage     = `{"jsonrpc":"2.0","method":"tools/call","id":"a","params":{"name":"execute","arguments":{"script":"return 42"}}}`
	discoverMessage = `{"jsonrpc":"2.0","method":"server/discover","id":1,"params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`
)

func TestStdioLegacy(t *testing.T) {
	input := strings.Join([]string{initMessage, readyMessage, listMessage, execMessage,
		`{"jsonrpc":"2.0","method":"ping","id":3}`,
		`{"jsonrpc":"2.0","method":"tools/call","id":4,"params":{"name":"capture"}}`,
	}, "\n")
	var out bytes.Buffer
	err := ServeStdio(t.Context(), strings.NewReader(input), &out, func(_ context.Context, name string, args json.RawMessage) (Result, error) {
		switch name {
		case "execute":
			if string(args) != `{"script":"return 42"}` {
				t.Errorf("unexpected args: %s", args)
			}
			return Result{Data: 42}, nil
		case "capture":
			return Result{PNG: []byte{0, 1, 2}}, nil
		}
		return Result{}, fmt.Errorf("unexpected tool %q", name)
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("wrong number of responses: %q", out.String())
	}
	for i, key := range []string{
		`"protocolVersion":"2025-11-25"`, `"tools":[`, `"structuredContent":{"value":42}`, `"result":{}`, `"data":"AAEC"`,
	} {
		if !json.Valid([]byte(lines[i])) || !strings.Contains(lines[i], key) {
			t.Fatalf("expected %s in %s", key, lines[i])
		}
	}
	if strings.Count(lines[1], `"inputSchema"`) != 4 || !strings.Contains(lines[2], `"id":"a"`) {
		t.Fatalf("unexpected response: %q", lines)
	}
}

func TestStudioResponseCaptureOptions(t *testing.T) {
	if err := validate("capture", json.RawMessage(`{"target":"studio","path":"Content/Orb.material","states":[{"name":"Idle"},{"name":"Full","inputs":{"charge":1}}]}`)); err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{`{"states":{}}`, `{"states":null}`} {
		if err := validate("capture", json.RawMessage(args)); err == nil {
			t.Errorf("accepted invalid capture %s", args)
		}
	}
}

func TestVFXCaptureOptions(t *testing.T) {
	if err := validate("capture", json.RawMessage(`{"target":"vfx","trigger":"rain","moving":false,"parameters":{"charge":0.4,"tint":[1,0,1,1]}}`)); err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{`{"trigger":true}`, `{"moving":"true"}`, `{"moving":null}`, `{"parameters":[]}`, `{"parameters":null}`} {
		if err := validate("capture", json.RawMessage(args)); err == nil {
			t.Errorf("accepted invalid capture %s", args)
		}
	}
}

func TestStdioErrorsAndModernDiscovery(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{discoverMessage, `"supportedVersions":["2026-07-28","2025-11-25"]`},
		{strings.Replace(discoverMessage, version, "2099-12-31", 1), `"code":-32022`},
		{strings.Replace(discoverMessage, "server/discover", "tools/list", 1), `"resultType":"complete"`},
		{strings.Replace(discoverMessage, "server/discover", "unknown", 1), `"code":-32601`},
		{"{x", `"code":-32700`},
		{"[]", `"code":-32600`},
		{execMessage, `"code":-32600`},
		{initMessage + "\n" + strings.Replace(execMessage, "script", "unknown", 1), `"code":-32602`},
		{initMessage + "\n" + execMessage, `"isError":true`},
	} {
		var out bytes.Buffer
		err := ServeStdio(t.Context(), strings.NewReader(tc.body), &out, func(context.Context, string, json.RawMessage) (Result, error) {
			return Result{}, errors.New("script failed")
		})
		if err != nil || !strings.Contains(out.String(), tc.want) {
			t.Errorf("input %s: expected %s, got %s (%v)", tc.body, tc.want, out.String(), err)
		}
	}
}

func TestStdioCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	started := make(chan struct{})
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- ServeStdio(ctx, r, &out, func(ctx context.Context, _ string, _ json.RawMessage) (Result, error) {
			close(started)
			<-ctx.Done()
			return Result{}, ctx.Err()
		})
	}()
	fmt.Fprintln(w, initMessage)
	fmt.Fprintln(w, execMessage)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("script never started")
	}
	fmt.Fprintln(w, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"a"}}`)
	fmt.Fprintln(w, listMessage)
	w.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `"id":"a"`) || !strings.Contains(out.String(), `"tools":[`) {
		t.Fatalf("cancellation did not suppress the result or blocked the next request: %s", out.String())
	}
}

func TestHTTPToolCancellation(t *testing.T) {
	started := make(chan context.Context, 1)
	handler := HTTPHandler("secret", func(ctx context.Context, _ string, _ json.RawMessage) (Result, error) {
		started <- ctx
		<-ctx.Done()
		return Result{}, ctx.Err()
	})
	post := func(session, body string) int {
		req := httptest.NewRequestWithContext(t.Context(), "POST", "http://127.0.0.1/mcp", strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer secret")
		req.Header.Set("MCP-Protocol-Version", legacyVersion)
		req.Header.Set("Mcp-Session-Id", session)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	const cancel = `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"a"}}`
	done := make(chan int, 1)
	go func() { done <- post("editor", execMessage) }()
	select {
	case ctx := <-started:
		if post("other", cancel) != 202 || ctx.Err() != nil {
			t.Fatal("another session cancelled the import")
		}
		if post("editor", cancel) != 202 || !errors.Is(ctx.Err(), context.Canceled) {
			t.Fatal("notification failed to cancel the import")
		}
	case code := <-done:
		t.Fatalf("unexpected status %d", code)
	case <-time.After(3 * time.Second):
		t.Fatal("request failed to start")
	}
	if code := <-done; code != 204 {
		t.Fatalf("unexpected cancelled response %d", code)
	}

	// A notification during post-commit drawing registration must not
	// turn an applied edit into an empty cancellation response.
	handler = HTTPHandler("secret", func(ctx context.Context, _ string, _ json.RawMessage) (Result, error) {
		if err := BeginCommit(ctx); err != nil {
			t.Fatal(err)
		}
		if post("editor", cancel) != 202 || ctx.Err() != nil {
			t.Fatal("late notification cancelled a committed edit")
		}
		return Result{}, nil
	})
	if code := post("editor", execMessage); code != 200 {
		t.Fatalf("unexpected committed response %d", code)
	}
}

func TestHTTPValidation(t *testing.T) {
	handler := HTTPHandler("secret", func(context.Context, string, json.RawMessage) (Result, error) {
		t.Fatal("invalid request reached handler")
		return Result{}, nil
	})
	for _, tc := range []struct {
		name, body, version, method string
		status                      int
		want                        string
	}{
		{"init", initMessage, "", "", 200, `"protocolVersion":"2025-11-25"`},
		{"initialized", readyMessage, legacyVersion, "", 202, ""},
		{"legacy", listMessage, legacyVersion, "", 200, `"tools":[`},
		{"modern", discoverMessage, version, "server/discover", 200, `"resultType":"complete"`},
		{"wrongVersion", discoverMessage, legacyVersion, "server/discover", 400, `"code":-32020`},
		{"missingMethod", discoverMessage, version, "", 400, `"code":-32020`},
		{"missingVersion", execMessage, "", "", 400, `"code":-32020`},
		{"host", execMessage, legacyVersion, "", 403, ""},
		{"origin", execMessage, legacyVersion, "", 403, ""},
		{"auth", execMessage, legacyVersion, "", 401, ""},
		{"oversize", strings.Repeat(" ", maxRequest+1), legacyVersion, "", 413, ""},
		{"legacyPath", execMessage, legacyVersion, "", 404, ""},
		{"get", "", legacyVersion, "", 405, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "http://127.0.0.1:39393/mcp", strings.NewReader(tc.body))
			req.RemoteAddr = "127.0.0.1:12345"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer secret")
			req.Header.Set("MCP-Protocol-Version", tc.version)
			req.Header.Set("Mcp-Method", tc.method)
			switch tc.name {
			case "host":
				req.Host = "untrusted.example"
			case "origin":
				req.Header.Set("Origin", "https://example.com")
			case "auth":
				req.Header.Del("Authorization")
			case "legacyPath":
				req.URL.Path = "/v1/actions"
			case "get":
				req.Method = "GET"
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body.String(), tc.status, tc.want)
			}
		})
	}
}

func TestAttachRoundTrip(t *testing.T) {
	server := httptest.NewServer(HTTPHandler("key", func(_ context.Context, name string, _ json.RawMessage) (Result, error) {
		if name == "execute" {
			return Result{}, errors.New("write permission required")
		}
		return Result{Data: object{"id": uint64(9007199254740993)}, PNG: []byte{1, 2, 3}}, nil
	}))
	defer server.Close()
	call := Client(server.URL+"/mcp", "key")
	got, err := call(t.Context(), "capture", nil)
	if err != nil || !bytes.Equal(got.PNG, []byte{1, 2, 3}) || got.Data.(object)["id"] != json.Number("9007199254740993") {
		t.Fatalf("got %#v, %v", got, err)
	}
	_, err = call(t.Context(), "execute", json.RawMessage(`{"script":"save()"}`))
	if err == nil || err.Error() != "write permission required" {
		t.Errorf("expected tool error, got %v", err)
	}
	for _, client := range []Handler{Client("http://example.com/mcp", "key"), Client(server.URL+"/mcp", "wrong")} {
		if _, err := client(t.Context(), "help", nil); err == nil {
			t.Error("expected remote host or token error")
		}
	}
}

func TestCaptureTimeItems(t *testing.T) {
	for _, tool := range tools {
		if tool.Name == "capture" {
			p := tool.InputSchema.Properties["times"]
			if p.Type != "array" || p.Items == nil || p.Items.Type != "number" {
				t.Fatal("times must describe numeric samples", p)
			}
			return
		}
	}
	t.Fatal("capture missing")
}
