package mcp

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
)

func localHost(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// HTTPHandler serves just POST /mcp. Bind its listener to 127.0.0.1.
// Replies are request-scoped JSON. There is no independent SSE stream.
func HTTPHandler(token string, h Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" {
			http.NotFound(w, r)
			return
		}
		if !localHost(r.Host) || !localHost(r.RemoteAddr) || len(r.Header.Values("Origin")) > 0 {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		auth := strings.Fields(r.Header.Get("Authorization"))
		if token == "" || len(auth) != 2 || !strings.EqualFold(auth[0], "Bearer") ||
			subtle.ConstantTimeCompare([]byte(auth[1]), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="kaiju"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media != "application/json" {
			http.Error(w, "Expected application/json", http.StatusUnsupportedMediaType)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
		if err != nil {
			status := http.StatusBadRequest
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				status = http.StatusRequestEntityTooLarge
			}
			http.Error(w, http.StatusText(status), status)
			return
		}
		req, res := parse(body)
		status := http.StatusBadRequest
		if res.Error == nil {
			res = validateHeaders(req, r.Header)
		}
		if res.Error == nil {
			if req.ID == nil {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			res = dispatch(r.Context(), req, h)
			if r.Context().Err() != nil {
				return
			}
			status = http.StatusOK
			if res.Error != nil && res.Error.Code == -32601 && req.Params.Meta.Version != "" {
				status = http.StatusNotFound
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(res)
	})
}

func validateHeaders(req request, header http.Header) response {
	v := header.Get("MCP-Protocol-Version")
	if req.Params.Meta.Version == "" {
		if v == legacyVersion || v == "" && req.Method == "initialize" {
			return response{}
		}
		if v != "" && v != version {
			return unsupported(req.ID, v)
		}
	}
	if v == "" || v != req.Params.Meta.Version || header.Get("Mcp-Method") != req.Method ||
		req.Method == "tools/call" && header.Get("Mcp-Name") != req.Params.Name {
		return failure(req.ID, -32020, "Missing or mismatched MCP headers")
	}
	if v != version {
		return unsupported(req.ID, v)
	}
	return response{}
}
