// Package session binds a capability-limited set of Go operations to Lua and MCP.
// It has no dependency on the engine, editor or graphics device.
package session

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/scripting"
)

//go:embed api.lua
var prelude string

type Args = map[string]any
type Operation struct {
	Name  string `json:"name"`
	Usage string `json:"usage"`
}
type Batch interface {
	Call(string, Args) (any, error)
	Commit() error
}
type Session struct {
	Tools        *Toolbox
	Mode         string
	Capabilities []string
	Operations   []Operation
	Begin        func(context.Context) Batch
	Capture      func(context.Context, Args) (mcp.Result, error)
}

func (s Session) Help(q string) []Operation {
	out := []Operation{}
	if s.Capture != nil && strings.Contains("render.capture", strings.ToLower(q)) {
		out = append(out, Operation{Name: "render.capture", Usage: "kaiju.render.capture(options) or kaiju.test.capture(options) requests one PNG after commit."})
	}
	for _, op := range append(slices.Clone(s.Operations), s.Tools.operations()...) {
		if strings.Contains(strings.ToLower(op.Name+" "+op.Usage), strings.ToLower(q)) {
			out = append(out, op)
		}
	}
	return out
}

// Handler serializes whole scripts, including their commit, while allowing
// discovery during execution. No session state is retained in a Lua VM.
func (s Session) Handler() mcp.Handler {
	if s.Mode == "editor" || s.Mode == "headless" {
		if s.Tools == nil {
			s.Tools = &Toolbox{}
		}
		s.Capabilities = append(slices.Clone(s.Capabilities), "tools")
	}
	gate := make(chan struct{}, 1)
	return func(ctx context.Context, tool string, raw json.RawMessage) (res mcp.Result, err error) {
		var a Args
		if len(raw) > 0 {
			if err = json.Unmarshal(raw, &a); err != nil {
				return
			}
		}
		q, _ := a["query"].(string)
		if tool == "help" {
			return mcp.Result{Data: s.Help(q)}, nil
		}
		info := Args{"mode": s.Mode, "capabilities": s.Capabilities}
		if tool == "inspect" && q == "session" {
			return mcp.Result{Data: info}, nil
		}
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		case <-ctx.Done():
			return res, ctx.Err()
		}
		if tool == "capture" {
			if s.Capture == nil {
				return res, errors.New("capture requires a renderer, attach to a live session")
			}
			return s.Capture(ctx, a)
		}
		b := s.Begin(ctx)
		var capture Args
		caps := s.Capabilities
		call := func(name string, args Args) (any, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			switch name {
			case "render.capture":
				if s.Capture == nil {
					return nil, errors.New("capture unavailable")
				}
				if capture != nil {
					return nil, errors.New("only one capture per script")
				}
				capture = maps.Clone(args)
				if capture == nil {
					capture = Args{}
				}
				return true, nil
			case "supports":
				return slices.Contains(caps, fmt.Sprint(args["name"])), nil
			case "help":
				q, _ := args["query"].(string)
				return s.Help(q), nil
			case "session":
				return info, nil
			}
			v, err := b.Call(name, args)
			if name == "history.preview" && err == nil {
				// A variation has no live UI or persistent effects.
				caps = []string{"stage", "assets", "history", "tools", "preview"}
				if s.Mode == "headless" && s.Capture != nil {
					caps = append(caps, "capture")
				}
				info["capabilities"] = caps
			}
			return v, err
		}
		switch tool {
		case "inspect":
			// This allowlist must never include a mutating operation.
			switch q {
			case "":
				if s.Mode == "game" {
					q = "game.state"
				} else {
					q = "stage.summary"
				}
			case "stage.summary", "stage.list", "stage.get", "assets.list", "assets.get", "actions.list", "actions.definitions", "game.state", "game.entity", "game.list", "stage.components", "selection", "history.list":
			default:
				return res, fmt.Errorf("unknown inspection %q, use help to discover queries", q)
			}
			if filter, ok := a["filter"].(string); ok {
				a["query"] = filter
			} else {
				delete(a, "query")
			}
			if _, ok := a["limit"]; !ok {
				a["limit"] = 100
			}
			v, e := call(q, a)
			if e != nil {
				return res, e
			}
			info["result"] = v
			return mcp.Result{Data: info}, nil
		case "execute":
			script, _ := a["script"].(string)
			if strings.TrimSpace(script) == "" {
				return res, errors.New("script is required")
			}
			if source, ok := b.(interface{ SetSource(string) }); ok {
				source.SetSource(script)
			}
			pending := &toolRun{registry: s.Tools}
			v, out, e := scripting.Run(ctx, script, prelude, pending.wrap(ctx, script, call))
			if e == nil {
				e = pending.failure
			}
			if e != nil {
				return res, fmt.Errorf("%s%w", out, e)
			}
			data := Args{"value": v, "output": out}
			if _, e = json.Marshal(data); e != nil {
				return res, e
			}
			if e = ctx.Err(); e != nil {
				return res, e
			}
			if e = b.Commit(); e != nil {
				return res, e
			}
			if e = pending.commit(); e != nil {
				return res, e
			}
			if report, ok := b.(interface{ Details() Args }); ok {
				maps.Copy(data, report.Details())
			}
			res.Data = data
			if opts, ok := a["capture"].(Args); ok {
				if capture == nil {
					capture = opts
				} else {
					for k, v := range opts {
						if _, set := capture[k]; !set {
							capture[k] = v
						}
					}
				}
			}
			if capture != nil {
				if s.Capture == nil {
					return res, errors.New("script committed, capture unavailable")
				}
				if v, ok := data["variation"]; ok {
					capture["variation"] = v
				}
				img, e := s.Capture(ctx, capture)
				if e != nil {
					return res, fmt.Errorf("script committed, then capture failed: %w", e)
				}
				data["capture"] = img.Data
				res.PNG = img.PNG
			}
			return res, nil
		default:
			return res, fmt.Errorf("unknown tool %q", tool)
		}
	}
}
