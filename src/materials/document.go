package materials

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"

	"kaijuengine.com/matrix"
)

const Version = 1

type Domain string

const (
	DomainSurface  Domain = "surface"
	DomainUnlit    Domain = "unlit"
	DomainLighting Domain = "lighting"
	DomainParticle Domain = "particle"
	DomainUI       Domain = "ui"
	DomainPost     Domain = "post"
	DomainDecal    Domain = "decal"
	DomainCompute  Domain = "compute"
	DomainCamera   Domain = "camera"
)

// Document is the durable source asset. IDs are stable references, independent
// of labels, slice order and editor coordinates. Functions are embedded so the
// compiled result never depends on a file search path or a mutable registry.
type Document struct {
	Version    int               `json:"version"`
	Name       string            `json:"name"`
	Domain     Domain            `json:"domain"`
	Parameters []Parameter       `json:"parameters,omitempty"`
	Functions  []Function        `json:"functions,omitempty"`
	Nodes      []Node            `json:"nodes"`
	Outputs    map[string]string `json:"outputs"`
}

type Parameter struct {
	// KeepBinding reserves a numeric field across quality variants even
	// when a static optimization eliminates its last shader reference.
	KeepBinding bool             `json:"keepBinding,omitempty"`
	ID          string           `json:"id"`
	Type        Type             `json:"type"`
	Default     []matrix.Float   `json:"default,omitempty"`
	Asset       string           `json:"asset,omitempty"`
	Label       string           `json:"label,omitempty"`
	Group       string           `json:"group,omitempty"`
	Description string           `json:"description,omitempty"`
	Range       *[2]matrix.Float `json:"range,omitempty"`
}

type Port struct {
	ID   string `json:"id"`
	Type Type   `json:"type"`
}

// Function declares the argument order and the type and node of its result.
type Function struct {
	ID     string `json:"id"`
	Label  string `json:"label,omitempty"`
	Inputs []Port `json:"inputs,omitempty"`
	Nodes  []Node `json:"nodes"`
	Result string `json:"result"`
	Output Type   `json:"output"`
}

// Args reference nodes in this scope in pin order. Ref selects the declaration
// for param, input, or call. Only const has an explicit Type and Value.
type Node struct {
	ID       string          `json:"id"`
	Op       string          `json:"op"`
	Args     []string        `json:"args,omitempty"`
	Ref      string          `json:"ref,omitempty"`
	Type     Type            `json:"type,omitempty"`
	Value    []matrix.Float  `json:"value,omitempty"`
	Label    string          `json:"label,omitempty"`
	Role     string          `json:"role,omitempty"`
	Position [2]matrix.Float `json:"position,omitzero"`
}

func New(name string, domain Domain) Document {
	return Document{Version: Version, Name: name, Domain: domain, Outputs: make(map[string]string)}
}

func Constant(id string, typ Type, values ...matrix.Float) Node {
	return Node{ID: id, Op: "const", Type: typ, Value: values}
}

func Apply(id, op string, args ...string) Node {
	return Node{ID: id, Op: op, Args: args}
}

// Encode permits incomplete graphs so an editor can save a draft.
func Encode(d Document) ([]byte, error) {
	if d.Version != Version {
		return nil, fmt.Errorf("unsupported material version %d", d.Version)
	}
	return json.MarshalIndent(d, "", "  ")
}

func Decode(data []byte) (Document, error) {
	var d Document
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return Document{}, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return Document{}, fmt.Errorf("trailing material data")
	}
	if d.Version != Version {
		return Document{}, fmt.Errorf("unsupported material version %d", d.Version)
	}
	return d, nil
}

// Diagnostic.Path uses slash-separated stable IDs. During lowering, nested
// call sites are included so tools can select the offending instance.
type Diagnostic struct {
	Path    string
	Stage   Stage
	Message string
}

func (d *Diagnostic) Error() string {
	if d.Stage != "" {
		return fmt.Sprintf("%s (%s): %s", d.Path, d.Stage, d.Message)
	}
	return d.Path + ": " + d.Message
}

func problem(path, format string, args ...any) error {
	return &Diagnostic{Path: path, Message: fmt.Sprintf(format, args...)}
}

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

func numericWidth(t Type) int {
	switch t {
	case Float, Bool, Int:
		return 1
	case Vec2, UV:
		return 2
	case Vec3, Color, WorldNormal, ObjectNormal, TangentNormal, WorldPosition, ObjectPosition, WorldDirection:
		return 3
	case Vec4:
		return 4
	case Mat3:
		return 9
	case Mat4:
		return 16
	}
	return 0
}

func resourceType(t Type) bool {
	return t == Texture2D || t == ColorTexture || t == Sampler
}

func validType(t Type) bool {
	return numericWidth(t) > 0 || resourceType(t) || t == Light || t == Surface
}

func checkValue(path string, t Type, v []matrix.Float) error {
	n := numericWidth(t)
	if n == 0 || len(v) != n {
		return problem(path, "invalid %q literal: expected %d components, got %d", t, n, len(v))
	}
	for _, x := range v {
		if matrix.IsNaN(x) || matrix.IsInf(float32(x), 0) {
			return problem(path, "expected finite f32 value")
		}
		if t == Int && (matrix.Floor(x) != x || x < -2147483648 || x >= 2147483648) {
			return problem(path, "expected signed 32-bit integer")
		}
		if t == Bool && x != 0 && x != 1 {
			return problem(path, "expected boolean 0 or 1")
		}
	}
	return nil
}
