// Package mcp exposes Kaiju's automation API over stdio and local Streamable
// HTTP. The protocol has no dependencies on a renderer, project, or editor.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	version       = "2026-07-28"
	legacyVersion = "2025-11-25"
	maxRequest    = 2 << 20
)

// Handler receives a validated tool name and a JSON object. Implementations
// own session permissions and synchronization of concurrent HTTP requests.
type Handler func(context.Context, string, json.RawMessage) (Result, error)

type Result struct {
	Data any
	PNG  []byte
}

type object = map[string]any

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  struct {
		Version string `json:"protocolVersion,omitempty"`
		Meta    struct {
			Version      string `json:"io.modelcontextprotocol/protocolVersion"`
			Capabilities object `json:"io.modelcontextprotocol/clientCapabilities"`
		} `json:"_meta"`
		Name      string          `json:"name,omitempty"`
		Arguments json.RawMessage `json:"arguments,omitempty"`
		RequestID json.RawMessage `json:"requestId,omitempty"`
	} `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func failure(id json.RawMessage, code int, message string) response {
	return response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message}}
}

func unsupported(id json.RawMessage, requested string) response {
	res := failure(id, -32022, "Unsupported protocol version")
	res.Error.Data = object{"supported": []string{version, legacyVersion}, "requested": requested}
	return res
}

func validID(id json.RawMessage) bool {
	if len(id) == 0 || id[0] == '"' {
		return true
	}
	var n int64
	return string(id) != "null" && json.Unmarshal(id, &n) == nil
}

func parse(data []byte) (request, response) {
	var req request
	if !json.Valid(data) {
		return req, failure(nil, -32700, "Parse error")
	}
	if json.Unmarshal(data, &req) != nil || req.JSONRPC != "2.0" || req.Method == "" || !validID(req.ID) {
		return req, failure(nil, -32600, "Invalid Request")
	}
	return req, response{}
}

type schema struct {
	Type       string              `json:"type"`
	Properties map[string]property `json:"properties"`
	Required   []string            `json:"required,omitempty"`
}

type property struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

type tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema schema `json:"inputSchema"`
}

var tools = []tool{
	{"execute", "Run a Lua script in the connected Kaiju session. Use help to discover functions.", schema{"object", map[string]property{
		"script":  {"string", "Lua source code. Return a value for structured output."},
		"params":  {"object", "Optional JSON inputs. Access them in Lua with kaiju.params()."},
		"capture": {"object", "Optional capture arguments for one PNG after the script commits."},
	}, []string{"script"}}},
	{"inspect", `Start with {"query":"session"} for mode, capabilities and project identity. Use capture.targets for supported fields and readiness, editor.state for the live workspace and operations.describe for an operation schema.`, schema{"object", map[string]property{
		"query":  {"string", "Read operation name. Use help to see operations with effect read."},
		"params": {"object", "Named arguments for the selected operation, e.g. id and time for animation.sample."},
		"id":     {"string", "Object identifier."},
		"limit":  {"integer", "Maximum number of results."},
		"filter": {"string", "Text or glob filter for stage, asset and component lists."},
	}, nil}},
	{"help", "Discover supported Kaiju operations and Lua examples. Exact matches include schemas. Use inspect with query operations.describe and params.name for one descriptor.", schema{"object", map[string]property{
		"query": {"string", "Namespace or search term. In authoring sessions try stage.create for all kinds, stage.create.sound for one field schema, or audio and gameplay for examples. In a live editor, search an action ID for its parameters and required permissions."},
	}, nil}},
	{"capture", "Capture a rendered frame as a PNG image.", schema{"object", map[string]property{
		"target":         {"string", "Inspect capture.targets for available targets including camera_preview, studio, playtest, game and offscreen passes."},
		"jobId":          {"string", "Completed editor playtest job ID. Omit checkpoint for final.png."},
		"checkpoint":     {"string", "Named frame from playtest.results for the playtest target."},
		"checkpoints":    {"array", "Playtest contact sheet in requested order. List 1..16 checkpoint names or @final. Optional against job ID for a baseline, candidate and difference sheet."},
		"pose":           {"object", "Headless studio pose, including clip and time."},
		"owner":          {"string", "Animation preview owner entity ID or unique Stage name."},
		"links":          {"object", "Temporary animation target slot to entity ID assignments."},
		"isolated":       {"boolean", "Show only the owner and bound target hierarchies in an animation preview."},
		"ground":         {"boolean", "Show the ground in headless studio."},
		"shadows":        {"boolean", "Enable shadows in headless studio."},
		"mesh":           {"string", "Offscreen studio mesh for headless or response-state views: sphere, cube, capsule, plane or project mesh ID."},
		"time":           {"number", "Sample Motion, UI, VFX, Studio shaders or offscreen transform clips at this time in seconds."},
		"dpr":            {"number", "UI pixels per logical pixel (0.5..4). Width and height are logical UI dimensions."},
		"backdrop":       {"string", "Optional project texture ID behind a UI capture. Preview only."},
		"scenario":       {"string", "Replay a pinned UI scenario using its saved view, data and inputs."},
		"suiteRevision":  {"string", "Require this UI scenario suite revision."},
		"image":          {"string", "UI scenario image: actual, baseline, diff or review (base, variation and difference side by side)."},
		"against":        {"string", "Reference variation for UI review, candidate for an animation sheet, or completed baseline jobId for playtest checkpoints."},
		"shared":         {"boolean", "Animation only. True selects shared workspace variations, false selects private variations. Omit to prefer private and fall back to shared."},
		"againstShared":  {"boolean", "Animation only. Override shared for the against side of a paired sheet."},
		"data":           {"object", "Binding data for a .kui capture."},
		"times":          {"array", "Animation or VFX contact sheet sample times in seconds, in row-major order (up to 16 cells)."},
		"shots":          {"array", "Headless studio cells (1..8) with variation, revision, rig, exposure or mesh. VFX cells (1..16) with label, time, yaw, pitch, studio, exposure, variation, parameters, layer, solo, moving, trigger, overdraw, qualityPercent or resolution."},
		"states":         {"array", "Studio response comparison in editor or headless mode. Provide 1..8 objects with a unique name and optional inputs mapping response IDs to numeric gameplay values. Use the current preview or specify path, id or variation. Returns per-cell parameters and RMSE against the first cell."},
		"revision":       {"string", "Require a specific animation, UI or material revision for capture."},
		"autoFrame":      {"boolean", "Fit sampled VFX geometry with shared framing."},
		"yaw":            {"number", "VFX orbit yaw in degrees."},
		"pitch":          {"number", "VFX pitch in degrees, negative looks down."},
		"studio":         {"string", "VFX background: night, studio, day or black."},
		"rig":            {"string", "Offscreen Studio lighting: studio, daylight or night."},
		"exposure":       {"number", "VFX or offscreen Studio exposure from 0.01 to 16."},
		"overdraw":       {"boolean", "Visualize VFX overlap."},
		"resolution":     {"string", "Live VFX rendering: full, half, quarter or adaptive."},
		"qualityPercent": {"integer", "Live VFX quality: 25, 50, 75 or 100."},
		"profileFrames":  {"integer", "Measure 1..120 completed Vulkan frames per live VFX sample."},
		"gpuBudgetMs":    {"number", "Select the fastest matching VFX shot within this median whole-editor GPU frame time."},
		"maxError":       {"number", "Maximum normalized RMS against a playtest baseline (default 0) or the first VFX shot with gpuBudgetMs."},
		"transparent":    {"boolean", "Use a transparent background for CPU VFX diagnostics."},
		"flipbook":       {"object", "VFX atlas: start, duration, frames and optional blend in frames. Use columns dividing frames."},
		"temporal":       {"object", "VFX motion and brightness analysis using increasing times or a flipbook. Optional loop (boolean) scores the seam. With times, compare names a second variation."},
		"columns":        {"integer", "Columns for a playtest, VFX or headless studio contact sheet."},
		"layer":          {"string", "Isolate a VFX layer by its exact name."},
		"solo":           {"array", "Only show these VFX layers. An empty list clears isolation."},
		"moving":         {"boolean", "Move the VFX source along a circular path."},
		"trigger":        {"string", "Fire a VFX trigger at tick zero. An empty string clears the preview trigger for this capture."},
		"parameters":     {"object", "VFX overrides for this capture by exact parameter name. Use numbers, XYZ or RGBA arrays. An empty object uses the authored defaults."},
		"path":           {"string", "Animation .kanim, UI .kui, headless VFX or Studio response sheet .material path under Content/."},
		"id":             {"string", "Animation, headless VFX or Studio response sheet material asset ID."},
		"span":           {"number", "Vertical span of a headless VFX preview or framing diameter in the editor."},
		"eye":            {"array", "Headless camera position [x,y,z]."},
		"frames":         {"integer", "Production Vulkan timing samples after warmup (1 to 240)."},
		"lookAt":         {"array", "World-space XYZ target."},
		"width":          {"integer", "Offscreen width in pixels."},
		"height":         {"integer", "Offscreen height in pixels."},
		"camera":         {"string", "Offscreen camera ID or name."},
		"variation":      {"string", "Name of a private offscreen preview or shared animation variation."},
		"settle":         {"integer", "Frames to wait before capture."},
	}, nil}},
}

// CaptureFieldTypes projects the MCP tool schema onto one target's supported fields.
func CaptureFieldTypes(fields []string) map[string]string {
	types := make(map[string]string, len(fields))
	for _, t := range tools {
		if t.Name == "capture" {
			for _, key := range fields {
				types[key] = t.InputSchema.Properties[key].Type
			}
			break
		}
	}
	return types
}

func validate(name string, args json.RawMessage) error {
	var params map[string]json.RawMessage
	if json.Unmarshal(args, &params) != nil || params == nil {
		return errors.New("arguments must be an object")
	}
	for _, t := range tools {
		if t.Name != name {
			continue
		}
		for _, key := range t.InputSchema.Required {
			if _, ok := params[key]; !ok {
				return fmt.Errorf("%s is required", key)
			}
		}
		for key, value := range params {
			prop, ok := t.InputSchema.Properties[key]
			if !ok {
				continue
			}
			var n int64
			var number float64
			if prop.Type == "boolean" && string(value) != "true" && string(value) != "false" ||
				prop.Type == "array" && value[0] != '[' || prop.Type == "number" && (string(value) == "null" || json.Unmarshal(value, &number) != nil) || prop.Type == "object" && value[0] != '{' || prop.Type == "string" && value[0] != '"' ||
				prop.Type == "integer" && (string(value) == "null" || json.Unmarshal(value, &n) != nil) {
				return fmt.Errorf("%s must be of type %s", key, prop.Type)
			}
		}
		return nil
	}
	return errors.New("unknown tool")
}

func toolResult(result Result, err error, modern bool) object {
	var content []object
	out := object{}
	if result.Data != nil && err == nil {
		var data []byte
		data, err = json.Marshal(result.Data)
		if err == nil {
			content = append(content, object{"type": "text", "text": string(data)})
			// Structured output before 2026-07-28 requires an object.
			if modern || bytes.HasPrefix(data, []byte("{")) {
				out["structuredContent"] = json.RawMessage(data)
			} else {
				out["structuredContent"] = object{"value": json.RawMessage(data)}
			}
		}
	}
	if err != nil {
		out["isError"] = true
		content = []object{{"type": "text", "text": err.Error()}}
	} else if len(result.PNG) != 0 {
		content = append(content, object{"type": "image", "mimeType": "image/png", "data": result.PNG})
	} else if len(content) == 0 {
		content = []object{{"type": "text", "text": "OK"}}
	}
	out["content"] = content
	return out
}

func dispatch(ctx context.Context, req request, h Handler) response {
	modern := req.Params.Meta.Version != ""
	if modern && req.Params.Meta.Version != version {
		return unsupported(req.ID, req.Params.Meta.Version)
	}
	server := object{"name": "kaiju", "version": "1.0.0"}
	caps := object{"tools": object{}}
	result := object{}
	if modern {
		result["resultType"] = "complete"
		result["_meta"] = object{"io.modelcontextprotocol/serverInfo": server}
	}
	switch req.Method {
	case "initialize":
		if modern {
			return failure(req.ID, -32601, "Method not found")
		}
		// A client proposing another handshake revision may accept ours.
		result["protocolVersion"] = legacyVersion
		result["serverInfo"] = server
		result["capabilities"] = caps
	case "server/discover":
		if !modern {
			return failure(req.ID, -32602, "Missing protocol version metadata")
		}
		result["supportedVersions"] = []string{version, legacyVersion}
		result["capabilities"] = caps
		result["ttlMs"], result["cacheScope"] = 0, "private"
	case "ping":
		// Legacy ping returns the empty result object.
	case "tools/list":
		result["tools"] = tools
		if modern {
			result["ttlMs"], result["cacheScope"] = 0, "private"
		}
	case "tools/call":
		args := req.Params.Arguments
		if args == nil {
			args = json.RawMessage("{}")
		}
		if err := validate(req.Params.Name, args); err != nil {
			return failure(req.ID, -32602, err.Error())
		}
		if err := ctx.Err(); err != nil {
			return failure(req.ID, -32603, err.Error())
		}
		value, err := h(ctx, req.Params.Name, args)
		for k, v := range toolResult(value, err, modern) {
			result[k] = v
		}
	default:
		return failure(req.ID, -32601, "Method not found")
	}
	return response{JSONRPC: "2.0", ID: req.ID, Result: result}
}
