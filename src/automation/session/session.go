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
type Batch interface {
	Call(string, Args) (any, error)
	Commit() error
}
type Session struct {
	// ExecuteTimeout is set by the launcher, never by an incoming request.
	// Zero keeps the standard script deadline.
	ExecuteTimeout time.Duration
	// Shutdown cancels pending background work and waits for cleanup, if supplied.
	Shutdown func()
	// Metadata snapshots project identity on demand, inside the request gate.
	// Only direct session inspection can request host filesystem paths.
	Metadata     func(ctx context.Context, includePaths bool) (Args, error)
	Tools        *Toolbox
	Mode         string
	Capabilities []string
	Operations   []Operation
	// HelpTopics may only read immutable or synchronized registry metadata.
	// Help can run concurrently with execution and never opens a transaction.
	HelpTopics func(operation, query string) []Args
	// Describe follows the same concurrency contract as HelpTopics.
	Describe func(Operation) Schema
	Begin    func(context.Context) Batch
	Capture  func(context.Context, Args) (mcp.Result, error)
}

func (s Session) Help(q string) []Operation {
	out := []Operation{}
	query := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(q)), "kaiju.")
	ops := []Operation{{Name: "params", Usage: "kaiju.params() returns the JSON inputs supplied to execute or CLI --params."}}
	if s.Capture != nil {
		ops = append(ops, Operation{Name: "render.capture", Usage: "kaiju.render.capture(options) or kaiju.test.capture(options) requests one PNG after commit."})
	}
	ops = append(ops, s.catalogOperations()...)
	for _, op := range append(ops, s.Tools.operations()...) {
		if s.HelpTopics != nil && query != "" {
			op.Topics = s.HelpTopics(op.Name, query)
		}
		if len(op.Topics) > 0 || strings.Contains(strings.ToLower(op.Name+" "+op.Usage), query) {
			op.Mode = s.Mode
			if op.Name == "session" {
				op.Capabilities = slices.Clone(s.Capabilities)
			}
			if op.Effect == Save {
				op.Requires = []string{"save"}
			}
			// Keep the full text search compact. Only expand the matched operation.
			if strings.EqualFold(op.Name, query) || len(op.Topics) > 0 {
				s.describe(&op)
			}
			out = append(out, op)
		}
	}
	return out
}

// Handler serializes whole scripts, including their commit, while allowing
// discovery during execution. No session state is retained in a Lua VM.
func (s Session) Handler() mcp.Handler {
	s.Capabilities = append(slices.Clone(s.Capabilities), "operations.describe")
	if s.Mode == "editor" || s.Mode == "headless" {
		if s.Tools == nil {
			s.Tools = &Toolbox{}
		}
		s.Capabilities = append(s.Capabilities, "tools", "extensions")
	}
	bindings := compileCatalog(s.catalogOperations())
	gate := make(chan struct{}, 1)
	return func(ctx context.Context, tool string, raw json.RawMessage) (res mcp.Result, err error) {
		var a Args
		if len(raw) > 0 {
			if err = json.Unmarshal(raw, &a); err != nil {
				return
			}
		}
		if a == nil {
			a = Args{}
		}
		q, _ := a["query"].(string)
		if tool == "help" {
			return mcp.Result{Data: s.Help(q)}, nil
		}
		info := Args{"mode": s.Mode, "apiVersion": 1, "capabilities": s.Capabilities}
		request := ctx
		timeout := scripting.DefaultTimeout
		if tool == "execute" && s.ExecuteTimeout > 0 {
			timeout = s.ExecuteTimeout
		}
		ctx, cancel := context.WithTimeout(request, timeout)
		defer cancel()
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		case <-ctx.Done():
			return res, ctx.Err()
		}
		discover := func(includePaths bool) (Args, error) {
			out := maps.Clone(info)
			if s.Metadata != nil {
				fields, err := s.Metadata(ctx, includePaths)
				if err != nil {
					return nil, err
				}
				maps.Copy(out, fields)
			}
			return out, nil
		}
		if tool == "inspect" && q == "session" {
			data, err := discover(true)
			return mcp.Result{Data: data}, err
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
			case "extensions.list", "extensions.describe":
				if s.Tools != nil {
					return s.Tools.inspectExtension(name, args)
				}
			case "params":
				if params, ok := a["params"].(Args); ok {
					return params, nil
				}
				return Args{}, nil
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
			case "operations.describe":
				return s.describeOperation(args)
			case "session":
				return discover(false)
			}
			if bindings.effects[name] == Save && !slices.Contains(caps, "save") {
				return nil, errors.New("save permission required")
			}
			v, err := b.Call(name, args)
			if name == "history.preview" && err == nil {
				// A variation has no live UI or persistent effects.
				caps = []string{"preview"}
				for _, cap := range s.Capabilities {
					switch cap {
					case "stage", "assets", "history", "animation", "components", "tools":
						caps = append(caps, cap)
					}
				}
				if s.Mode == "headless" && s.Capture != nil {
					caps = append(caps, "capture")
				}
				info["capabilities"] = caps
			}
			return v, err
		}
		switch tool {
		case "inspect":
			if q == "" {
				q = "stage.summary"
				if s.Mode == "game" {
					q = "game.state"
				}
			}
			if bindings.effects[q] != Read {
				return res, fmt.Errorf("unknown inspection %q, use help to discover read operations", q)
			}
			// Keep the operation selector distinct from the operation's own query.
			opts := Args{}
			if nested, exists := a["params"]; exists {
				var ok bool
				opts, ok = nested.(Args)
				if !ok {
					return res, errors.New("inspect params must be an object")
				}
			}
			for k, v := range a {
				if k != "query" && k != "params" && k != "filter" {
					opts[k] = v
				}
			}
			if filter, exists := a["filter"]; exists {
				if _, ok := filter.(string); !ok {
					return res, fmt.Errorf("filter must be a string")
				}
				opts["query"] = filter
			}
			if _, ok := opts["limit"]; !ok && strings.HasSuffix(q, ".list") {
				opts["limit"] = 100
			}
			v, e := call(q, opts)
			if e != nil {
				return res, e
			}
			info["result"] = v
			return mcp.Result{Data: info}, nil
		case "execute":
			if v, present := a["params"]; present {
				if _, ok := v.(Args); !ok {
					return res, errors.New("execute params must be an object")
				}
			}
			script, _ := a["script"].(string)
			if strings.TrimSpace(script) == "" {
				return res, errors.New("script is required")
			}
			if source, ok := b.(interface{ SetSource(string) }); ok {
				source.SetSource(script)
			}
			pending := &toolRun{registry: s.Tools, catalog: bindings}
			v, out, e := scripting.RunWithTimeout(ctx, timeout, script, bindings.prelude, pending.wrap(ctx, script, call))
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
			// Offline rendering can outlast script execution. Only an adapter
			// that queued a long operation may extend the commit and capture
			// deadline. Client disconnects and request cancellation still apply.
			if job, ok := b.(interface {
				LongCommit() bool
				SetCommitContext(context.Context)
			}); ok && job.LongCommit() {
				var stop context.CancelFunc
				ctx, stop = context.WithTimeout(request, 30*time.Minute)
				defer stop()
				job.SetCommitContext(ctx)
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
