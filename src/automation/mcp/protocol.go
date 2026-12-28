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

type itemType struct {
	Type string `json:"type"`
}

type property struct {
	Type        string    `json:"type"`
	Description string    `json:"description"`
	Items       *itemType `json:"items,omitempty"`
}

type tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema schema `json:"inputSchema"`
}

var tools = []tool{
	{"execute", "Run a Lua script in the connected Kaiju session. Use help to discover functions.", schema{"object", map[string]property{
		"script":  {Type: "string", Description: "Lua source code. Return a value for structured output."},
		"params":  {Type: "object", Description: "Optional JSON inputs. Access them in Lua with kaiju.params()."},
		"capture": {Type: "object", Description: "Optional capture arguments for one PNG after the script commits."},
	}, []string{"script"}}},
	{"inspect", `Start with {"query":"session"} for mode, capabilities and project identity. Use capture.targets for supported fields and readiness, editor.state for the live workspace and operations.describe for an operation schema.`, schema{"object", map[string]property{
		"query":  {Type: "string", Description: "Read operation name. Use help to see operations with effect read."},
		"params": {Type: "object", Description: "Named arguments for the selected operation, e.g. id and time for animation.sample."},
		"id":     {Type: "string", Description: "Object identifier."},
		"limit":  {Type: "integer", Description: "Maximum number of results."},
		"filter": {Type: "string", Description: "Text or glob filter for stage, asset and component lists."},
	}, nil}},
	{"help", "Discover supported Kaiju operations and Lua examples. Exact matches include schemas. Use inspect with query operations.describe and params.name for one descriptor.", schema{"object", map[string]property{
		"query": {Type: "string", Description: "Namespace or search term. In authoring sessions try stage.create for all kinds, stage.create.sound for one field schema, or audio and gameplay for examples. In a live editor, search an action ID for its parameters and required permissions."},
	}, nil}},
	{"capture", "Capture a rendered frame as a PNG image.", schema{"object", map[string]property{
		"target":         {Type: "string", Description: "Inspect capture.targets for available targets including camera_preview, terrain, studio, playtest, game and offscreen passes."},
		"jobId":          {Type: "string", Description: "Completed editor playtest job ID. Omit checkpoint for final.png."},
		"checkpoint":     {Type: "string", Description: "Named frame from playtest.results for the playtest target."},
		"name":           {Type: "string", Description: "Export filename for the motion_review target, e.g. Intro.mp4."},
		"checkpoints":    {Type: "array", Description: "Playtest contact sheet in requested order. List 1..16 checkpoint names or @final. Optional against job ID for a baseline, candidate and difference sheet.", Items: &itemType{"string"}},
		"pose":           {Type: "object", Description: "Headless studio pose, including clip and time."},
		"owner":          {Type: "string", Description: "Animation preview owner entity ID or unique Stage name."},
		"links":          {Type: "object", Description: "Temporary animation target slot to entity ID assignments."},
		"isolated":       {Type: "boolean", Description: "Show only the owner and bound target hierarchies in an animation preview."},
		"ground":         {Type: "boolean", Description: "Show the ground in headless studio."},
		"shadows":        {Type: "boolean", Description: "Enable shadows in headless studio."},
		"mesh":           {Type: "string", Description: "Offscreen studio mesh for headless or response-state views: sphere, cube, capsule, plane or project mesh ID."},
		"time":           {Type: "number", Description: "Sample Motion, UI, VFX, Studio shaders or offscreen transform clips at this time in seconds."},
		"dpr":            {Type: "number", Description: "UI pixels per logical pixel (0.5..4). Width and height are logical UI dimensions."},
		"backdrop":       {Type: "string", Description: "Optional project texture ID behind a UI capture. Preview only."},
		"scenario":       {Type: "string", Description: "Replay a pinned UI scenario using its saved view, data and inputs."},
		"suiteRevision":  {Type: "string", Description: "Require this UI scenario suite revision."},
		"image":          {Type: "string", Description: "UI scenario image: actual, baseline, diff or review (base, variation and difference side by side)."},
		"against":        {Type: "string", Description: "Reference variation for UI review, candidate for an animation sheet, or completed baseline jobId for playtest checkpoints."},
		"shared":         {Type: "boolean", Description: "Animation only. True selects shared workspace variations, false selects private variations. Omit to prefer private and fall back to shared."},
		"againstShared":  {Type: "boolean", Description: "Animation only. Override shared for the against side of a paired sheet."},
		"data":           {Type: "object", Description: "Binding data for a .kui capture."},
		"times":          {Type: "array", Description: "Motion, motion_review, animation or VFX contact sheet sample times in seconds, in row-major order (up to 16 cells).", Items: &itemType{"number"}},
		"shots":          {Type: "array", Description: "Headless studio cells (1..8) with variation, revision, rig, exposure or mesh. VFX cells (1..16) with label, time, yaw, pitch, studio, exposure, variation, parameters, layer, solo, moving, trigger, overdraw, qualityPercent or resolution.", Items: &itemType{"object"}},
		"states":         {Type: "array", Description: "Studio response comparison in editor or headless mode. Provide 1..8 objects with a unique name and optional inputs mapping response IDs to numeric gameplay values. Use the current preview or specify path, id or variation. Returns per-cell parameters and RMSE against the first cell.", Items: &itemType{"object"}},
		"revision":       {Type: "string", Description: "Require a specific animation, UI or material revision for capture."},
		"autoFrame":      {Type: "boolean", Description: "Fit sampled VFX geometry with shared framing."},
		"yaw":            {Type: "number", Description: "VFX orbit yaw in degrees."},
		"pitch":          {Type: "number", Description: "VFX pitch in degrees, negative looks down."},
		"studio":         {Type: "string", Description: "VFX background: night, studio, day or black."},
		"rig":            {Type: "string", Description: "Offscreen Studio lighting: studio, daylight or night."},
		"exposure":       {Type: "number", Description: "VFX or offscreen Studio exposure from 0.01 to 16."},
		"overdraw":       {Type: "boolean", Description: "Visualize VFX overlap."},
		"resolution":     {Type: "string", Description: "Live VFX rendering: full, half, quarter or adaptive."},
		"qualityPercent": {Type: "integer", Description: "Live VFX quality: 25, 50, 75 or 100."},
		"profileFrames":  {Type: "integer", Description: "Measure 1..120 completed Vulkan frames per live VFX sample."},
		"gpuBudgetMs":    {Type: "number", Description: "Select the fastest matching VFX shot within this median whole-editor GPU frame time."},
		"maxError":       {Type: "number", Description: "Maximum normalized RMS against a playtest baseline (default 0) or the first VFX shot with gpuBudgetMs."},
		"transparent":    {Type: "boolean", Description: "Use a transparent background for CPU VFX diagnostics."},
		"flipbook":       {Type: "object", Description: "VFX atlas: start, duration, frames and optional blend in frames. Use columns dividing frames."},
		"temporal":       {Type: "object", Description: "VFX motion and brightness analysis using increasing times or a flipbook. Optional loop (boolean) scores the seam. With times, compare names a second variation."},
		"columns":        {Type: "integer", Description: "Columns for a playtest, VFX or headless studio contact sheet."},
		"layer":          {Type: "string", Description: "Isolate a VFX layer by its exact name."},
		"solo":           {Type: "array", Description: "Only show these VFX layers. An empty list clears isolation.", Items: &itemType{"string"}},
		"moving":         {Type: "boolean", Description: "Move the VFX source along a circular path."},
		"trigger":        {Type: "string", Description: "Fire a VFX trigger at tick zero. An empty string clears the preview trigger for this capture."},
		"parameters":     {Type: "object", Description: "VFX overrides for this capture by exact parameter name. Use numbers, XYZ or RGBA arrays. An empty object uses the authored defaults."},
		"path":           {Type: "string", Description: "Animation .kanim, UI .kui, headless VFX or Studio response sheet .material path under Content/."},
		"id":             {Type: "string", Description: "Animation, headless VFX or Studio response sheet material asset ID."},
		"span":           {Type: "number", Description: "Vertical span of a headless VFX preview or framing diameter in the editor."},
		"eye":            {Type: "array", Description: "Headless camera position [x,y,z].", Items: &itemType{"number"}},
		"frames":         {Type: "integer", Description: "Production Vulkan timing samples after warmup (1 to 240)."},
		"lookAt":         {Type: "array", Description: "World-space XYZ target.", Items: &itemType{"number"}},
		"width":          {Type: "integer", Description: "Offscreen width in pixels."},
		"height":         {Type: "integer", Description: "Offscreen height in pixels."},
		"camera":         {Type: "string", Description: "Offscreen camera ID or name."},
		"variation":      {Type: "string", Description: "Name of a private offscreen preview or shared animation variation."},
		"settle":         {Type: "integer", Description: "Frames to wait before capture."},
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
