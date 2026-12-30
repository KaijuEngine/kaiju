package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"time"

	"kaijuengine.com/automation/mcp"
)

// Only retry a single, literal status read. An execute request can contain
// arbitrary other operations, including a second rebuild.
var pluginStatusLua = regexp.MustCompile(`^\s*(?:return\s+)?actions\.status\s*\(\s*(?:'plugin-[A-Z2-7]+'|"plugin-[A-Z2-7]+")\s*\)\s*;?\s*$`)
var pluginStatusID = regexp.MustCompile(`^plugin-[A-Z2-7]+$`)

func pluginStatusRead(tool string, raw json.RawMessage) bool {
	var args map[string]json.RawMessage
	if json.Unmarshal(raw, &args) != nil {
		return false
	}
	switch tool {
	case "inspect":
		var query string
		var params struct{ ID string }
		return json.Unmarshal(args["query"], &query) == nil && query == "actions.status" && json.Unmarshal(args["params"], &params) == nil && pluginStatusID.MatchString(params.ID)
	case "execute":
		var script string
		return len(args) == 1 && json.Unmarshal(args["script"], &script) == nil && pluginStatusLua.MatchString(script)
	}
	return false
}

func resumePluginStatus(next mcp.Handler) mcp.Handler {
	return func(ctx context.Context, tool string, args json.RawMessage) (mcp.Result, error) {
		if !pluginStatusRead(tool, args) {
			return next(ctx, tool, args)
		}
		ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		for {
			res, err := next(ctx, tool, args)
			var network net.Error
			if err == nil || (!errors.As(err, &network) && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF)) {
				return res, err
			}
			select {
			case <-ctx.Done():
				return mcp.Result{}, fmt.Errorf("plugin restart readiness unconfirmed, retry status with the same job ID: %w", ctx.Err())
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
}
