package session

import (
	"fmt"
	"strings"
)

// Field uses LuaLS types, shared with the generated extension API. Omitted
// optional means required. Classes carry the definitions of named types.
type Field struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Optional bool   `json:"optional,omitempty"`
}

func (f Field) Label() string {
	if f.Optional {
		return f.Name + "?"
	}
	return f.Name
}

type Signature struct {
	Name       string  `json:"name"`
	Parameters []Field `json:"parameters,omitempty"`
	Returns    string  `json:"returns"`
}

// Schema describes a single operation. Parameters are named arguments to
// dispatch (inspect.params for reads). Signatures describe Lua wrappers,
// which may use positional arguments or supply fields from a receiver.
type Schema struct {
	Parameters []Field `json:"parameters"`
	// OpenOptions indicates a generic table or operation-specific extra
	// fields, for example capture parameters that depend on the target.
	OpenOptions       bool               `json:"openOptions,omitempty"`
	Defaults          Args               `json:"defaults,omitempty"`
	Returns           string             `json:"returns"`
	ResultFields      []Field            `json:"resultFields,omitempty"`
	Signatures        []Signature        `json:"signatures,omitempty"`
	Classes           map[string][]Field `json:"classes,omitempty"`
	Example           string             `json:"example,omitempty"`
	RequiredWorkspace string             `json:"requiredWorkspace,omitempty"`
	Workspaces        []string           `json:"workspaces,omitempty"`
	Undoable          bool               `json:"undoable"`
	Async             bool               `json:"async"`
}

func (s Session) describe(op *Operation) {
	var d Schema
	switch op.Name {
	case "operations.describe":
		d.Parameters = []Field{{"name", "string", false}}
		d.Returns = "table"
		d.Example = `return kaiju.describe("session")`
		d.ResultFields = []Field{{"name", "string", false}, {"mode", "string", false}, {"schema", "table", false}, {"topics", "table[]", true}}
	case "params", "session":
		d.Returns = "table"
		d.Example = "return kaiju." + op.Name + "()"
		if op.Name == "session" {
			d.ResultFields = []Field{{"mode", "string", false}, {"apiVersion", "integer", false}, {"capabilities", "string[]", false}}
			if s.Mode != "game" {
				d.ResultFields = append(d.ResultFields, Field{"project", "table", true}, Field{"stage", "table", true},
					Field{"sdk", "table", true}, Field{"editorVersion", "number", true}, Field{"editorRevision", "string", true},
					Field{"editorModified", "boolean", true}, Field{"permissions", "table", true})
			}
			if s.Mode == "editor" {
				d.ResultFields = append(d.ResultFields, Field{"workspace", "string", true})
			}
		}
	case "capture", "render.capture":
		d.Parameters = []Field{{"target", "string", true}}
		d.OpenOptions = true
		d.Returns = "boolean"
		d.Example = "return kaiju.render.capture(kaiju.params())"
		d.Async = true
	case "capture.targets":
		d.Parameters = []Field{{"target", "string", true}}
		d.Returns = "table"
		d.Example = "return kaiju.capture.targets()"
	default:
		if s.Describe != nil {
			d = s.Describe(*op)
		}
		if strings.HasPrefix(op.Name, "tools.") || op.Name == "editor.tool" {
			d.Example = op.Usage
			d.OpenOptions = true
		}
	}
	if d.Parameters == nil {
		if op.Bind && (len(d.Signatures) == 0 || len(d.Signatures[0].Parameters) > 0) {
			d.OpenOptions = true
		}
		d.Parameters = []Field{}
	}
	if d.Returns == "" {
		d.Returns = "any"
	}
	if d.Example == "" && op.Bind {
		d.Example = "return kaiju." + op.Name + "(kaiju.params())"
	}
	if op.Effect == Edit {
		d.Undoable = true
	}
	op.Schema = &d
}

// Topics narrow a descriptor without creating another callable operation.
// Do not treat a substring match, tag or grouped search as an exact lookup.
func (s Session) describeOperation(args Args) (Operation, error) {
	name, _ := args["name"].(string)
	name = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "kaiju.")
	if name == "" {
		return Operation{}, fmt.Errorf("operations.describe requires name")
	}
	var topic *Operation
	for _, op := range s.Help(name) {
		if strings.EqualFold(name, op.Name) {
			return op, nil
		}
		if len(op.Topics) == 1 {
			id, _ := op.Topics[0]["name"].(string)
			if strings.EqualFold(name, id) || strings.EqualFold(name, op.Name+"."+id) {
				topic = &op
			}
		}
	}
	if topic != nil {
		return *topic, nil
	}
	return Operation{}, fmt.Errorf("unknown operation %q in %s session", name, s.Mode)
}
