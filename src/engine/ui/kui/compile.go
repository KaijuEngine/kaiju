package kui

import (
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxOutput       = 1 << 20
	maxDependencies = 64
	maxSteps        = 16384
)

// Resolver reads a project component or stylesheet by content ID.
type Resolver func(id string) (string, error)

// Node maps an expanded occurrence back to its authored node and byte range.
// Source is the component content ID, or empty for the root document.
type Node struct {
	Key    string `json:"key"`
	Path   string `json:"path"`
	Tag    string `json:"tag"`
	Source string `json:"source,omitempty"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
}

type Result struct {
	HTML         string   `json:"html"`
	Nodes        []Node   `json:"nodes"`
	Props        []Prop   `json:"props"`
	Actions      []string `json:"actions"`
	Dependencies []string `json:"dependencies"`
	Assets       []string `json:"assets"`
}

type compiler struct {
	owner                string
	result               Result
	resolve              func(id, ext string) (string, error)
	docs                 map[string]*Document
	kinds                map[string]string
	assets, actions, ids map[string]bool
	out                  strings.Builder
	steps, bytes         int
	observeUse           func(string, map[string]any)
}

func newCompiler() *compiler {
	return &compiler{
		docs: map[string]*Document{}, kinds: map[string]string{},
		assets: map[string]bool{}, actions: map[string]bool{}, ids: map[string]bool{},
	}
}

// Validate checks a document graph without data or controls. The resolver
// receives each dependency's expected extension (.css or .kui) once.
func Validate(source string, resolve func(id, ext string) (string, error)) error {
	_, err := StaticAssets(source, resolve)
	return err
}

// StaticAssets returns texture IDs even in inactive branches and linked CSS.
// Data-driven textures must be exported by the project providing those data.
func StaticAssets(source string, resolve func(id, ext string) (string, error)) ([]string, error) {
	d, err := Parse(source)
	if err != nil {
		return nil, err
	}
	c := newCompiler()
	c.resolve = resolve
	if err = c.load(d, source); err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(c.assets)), nil
}

// Compile validates every component dependency and produces static Kaiju
// markup. Bindings only read JSON data. No project code runs here.
func Compile(source string, data map[string]any, resolve Resolver) (*Result, error) {
	return compileComponent(source, data, resolve, nil)
}

// InstanceData returns the bound properties of one rendered use. Resolve
// repeats, defaults and slots through the same expansion as the game.
func InstanceData(source string, data map[string]any, resolve Resolver, path string) (map[string]any, error) {
	var found map[string]any
	_, err := compileComponent(source, data, resolve, func(p string, values map[string]any) {
		if p == path {
			found = values
		}
	})
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, fmt.Errorf("no rendered component at %q", path)
	}
	return found, nil
}

func compileComponent(source string, data map[string]any, resolve Resolver, observe func(string, map[string]any)) (*Result, error) {
	d, err := Parse(source)
	if err != nil {
		return nil, err
	}
	values, err := input(data)
	if err != nil {
		return nil, err
	}
	ctx, err := d.bind("", values)
	if err != nil {
		return nil, err
	}
	c := newCompiler()
	c.observeUse = observe
	if resolve != nil {
		c.resolve = func(id, _ string) (string, error) { return resolve(id) }
	}
	c.out.WriteString(`<!doctype html><html data-kaiju-trim-indent><head>`)
	if err = c.load(d, source); err != nil {
		return nil, err
	}
	c.out.WriteString("</head>")
	if err = c.render(d.Nodes[0], ctx, "", 0); err != nil {
		return nil, err
	}
	c.out.WriteString("</html>")
	if c.out.Len() > maxOutput {
		return nil, fmt.Errorf("expanded KUI exceeds %d bytes", maxOutput)
	}
	c.result.HTML = c.out.String()
	if strings.Contains(c.result.HTML, "{{") {
		return nil, fmt.Errorf("template directives unavailable in KUI")
	}
	c.result.Props = d.Props
	c.result.Assets = slices.Sorted(maps.Keys(c.assets))
	c.result.Actions = slices.Sorted(maps.Keys(c.actions))
	c.result.Dependencies = slices.Sorted(maps.Keys(c.kinds))
	return &c.result, nil
}

// Load styles and components once, in declaration then first-use order.
// Presence in kinds but not docs denotes an active component on the stack.
func (c *compiler) load(d *Document, source string) error {
	maps.Copy(c.assets, d.assets)
	for _, name := range d.Actions {
		c.actions[name] = true
	}
	for _, n := range d.Styles {
		if id := n.Attrs["src"]; id != "" {
			if err := c.dependency(id, ".css"); err != nil {
				return err
			}
		} else {
			c.style(source[n.Inner:n.Close], c.owner)
		}
	}
	for _, n := range d.Nodes {
		if n.Tag == "use" {
			id := n.Attrs["src"]
			if err := c.dependency(id, ".kui"); err != nil {
				return err
			}
			if err := c.docs[id].checkUse(n); err != nil {
				return fmt.Errorf("instance %q: %w", n.Key, err)
			}
			for _, p := range c.docs[id].Props {
				if v := n.Attrs[strings.ToLower(p.Name)]; p.Type == "texture" && v != "" && exactBinding(v) == "" {
					c.assets[v] = true
				}
			}
		}
	}
	return nil
}

func (c *compiler) style(css, owner string) {
	if owner == "" {
		c.out.WriteString("<style>")
	} else {
		c.out.WriteString(`<style data-kui-source="` + escape(owner) + `">`)
	}
	c.out.WriteString(css)
	c.out.WriteString("</style>")
}

func (c *compiler) dependency(id, kind string) error {
	if prev := c.kinds[id]; prev != "" {
		if prev != kind {
			return fmt.Errorf("inconsistent dependency type for %q", id)
		}
		if kind == ".kui" && c.docs[id] == nil {
			return fmt.Errorf("component cycle at %q", id)
		}
		return nil
	}
	if len(c.kinds) >= maxDependencies {
		return fmt.Errorf("KUI dependency limit exceeded")
	}
	if c.resolve == nil {
		return fmt.Errorf("resolver required for %q", id)
	}
	c.kinds[id] = kind
	source, err := c.resolve(id, kind)
	if err != nil {
		return fmt.Errorf("resolve %q: %w", id, err)
	}
	c.bytes += len(source)
	if len(source) > maxSource || c.bytes > maxOutput || !utf8.ValidString(source) {
		return fmt.Errorf("KUI dependency size or encoding error for %q", id)
	}
	if kind == ".css" {
		if err = validateCSS(source, false, c.assets); err != nil {
			return fmt.Errorf("stylesheet %q: %w", id, err)
		}
		c.style(source, id)
		return nil
	}
	doc, err := Parse(source)
	if err != nil {
		return fmt.Errorf("component %q: %w", id, err)
	}
	previous := c.owner
	c.owner = id
	err = c.load(doc, source)
	c.owner = previous
	if err != nil {
		return fmt.Errorf("component %q: %w", id, err)
	}
	c.docs[id] = doc
	return nil
}

func escape(v string) string {
	// Keep data containing Go template delimiters literal even if the host
	// passes the compiled string through the standard template entry point.
	return strings.ReplaceAll(html.EscapeString(v), "{", "&#123;")
}

func (c *compiler) render(n *Element, ctx scope, parent string, depth int) error {
	if c.out.Len() > maxOutput || len(c.result.Nodes) >= maxNodes || depth >= maxDepth {
		return fmt.Errorf("expanded KUI size, node or depth limit exceeded")
	}
	if n.Tag == "" {
		text, err := ctx.interpolate(n.text)
		if err != nil {
			return fmt.Errorf("text at byte %d: %w", n.Start, err)
		}
		c.out.WriteString(escape(text))
		return nil
	}
	path := n.Key
	if parent != "" {
		path = parent + "/" + n.Key
	}
	repeat := n.Attrs["repeat"]
	if repeat == "" {
		return c.instance(n, ctx, path, depth)
	}
	v, err := lookup(ctx.values, repeat)
	if err != nil {
		return err
	}
	list, ok := v.([]any)
	if !ok {
		return fmt.Errorf("repeat %q requires a list", repeat)
	}
	seen := map[string]bool{}
	row := ctx
	row.values = maps.Clone(ctx.values)
	for _, entry := range list {
		item, ok := entry.(map[string]any)
		if !ok {
			return fmt.Errorf("repeat %q requires object items", repeat)
		}
		value, err := lookup(item, n.Attrs["by"])
		if err != nil {
			return err
		}
		switch value.(type) {
		case string, json.Number:
		default:
			return fmt.Errorf("repeat %q requires string or numeric keys", repeat)
		}
		id, _ := scalar(value)
		if id == "" || seen[id] {
			return fmt.Errorf("empty or duplicate item key %q in %q", id, repeat)
		}
		seen[id] = true
		row.values["item"] = item
		if err = c.instance(n, row, path+"["+url.PathEscape(id)+"]", depth); err != nil {
			return err
		}
	}
	return nil
}

func (c *compiler) instance(n *Element, ctx scope, path string, depth int) error {
	c.steps++
	if c.steps > maxSteps || len(path) > 4096 || c.out.Len() > maxOutput || len(c.result.Nodes) >= maxNodes {
		return fmt.Errorf("KUI expansion limit exceeded")
	}
	if condition := n.Attrs["if"]; condition != "" {
		v, err := lookup(ctx.values, condition)
		if err != nil {
			return err
		}
		visible, ok := v.(bool)
		if !ok {
			return fmt.Errorf("if %q requires a bool", condition)
		}
		if !visible {
			return nil
		}
	}
	tag := n.Tag
	children := n.children
	child := ctx
	if tag == "use" {
		doc := c.docs[n.Attrs["src"]]
		var err error
		child, err = ctx.instantiate(n, doc)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if c.observeUse != nil {
			c.observeUse(path, child.values)
		}
		children = doc.Nodes[:1]
		tag = "div"
	} else if tag == "slot" {
		if supplied, ok := ctx.slots[n.Attrs["name"]]; ok {
			child, children = supplied.scope, supplied.children
		}
		tag = "div"
	} else if tag == "body" && depth > 0 {
		tag = "div"
	}
	c.result.Nodes = append(c.result.Nodes, Node{Key: n.Key, Path: path, Tag: tag, Source: ctx.source, Start: n.Start, End: n.End})
	c.out.WriteString("<" + tag + ` data-kui-path="` + escape(path) + `"`)
	if n.control != "" && ctx.source == "" {
		c.out.WriteString(` data-kui-bind="` + n.control + `"`)
	}
	if err := c.attributes(n, ctx); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	c.out.WriteByte('>')
	if isVoid(tag) {
		return nil
	}
	start := c.out.Len()
	for _, ch := range children {
		if err := c.render(ch, child, path, depth+1); err != nil {
			return err
		}
	}
	// A label only gets a native child when markup contains a text node.
	if n.control != "" && tag == "label" && strings.TrimSpace(c.out.String()[start:]) == "" {
		c.out.WriteString("&#8203;")
	}
	c.out.WriteString("</" + tag + ">")
	return nil
}

func (c *compiler) attributes(n *Element, ctx scope) error {
	for _, k := range slices.Sorted(maps.Keys(n.Attrs)) {
		if n.Tag == "use" && k != "variant" && k != "class" && k != "style" {
			continue
		}
		v := n.Attrs[k]
		switch k {
		case "key", "if", "repeat", "by", "slot", "bind":
			continue
		case "style": // already parsed as static CSS
		default:
			if isBoolean(k) && exactBinding(v) != "" {
				value, err := lookup(ctx.values, exactBinding(v))
				if err != nil {
					return err
				}
				b, ok := value.(bool)
				if !ok {
					return fmt.Errorf("%s requires a bool", k)
				}
				if !b {
					continue
				}
				v = ""
			} else {
				var err error
				v, err = ctx.interpolate(v)
				if err != nil {
					return err
				}
			}
		}
		switch k {
		case "variant":
			k = "data-variant"
		case "id":
			if v == "" || c.ids[v] {
				return fmt.Errorf("empty or duplicate HTML ID %q", v)
			}
			c.ids[v] = true
		case "src":
			if !assetID.MatchString(v) {
				return fmt.Errorf("expected project texture ID")
			}
			c.assets[v] = true
		}
		if c.out.Len()+len(v) > maxOutput {
			return fmt.Errorf("expanded KUI size limit exceeded")
		}
		c.out.WriteString(" " + k + `="` + escape(v) + `"`)
	}
	return nil
}

func isBoolean(k string) bool {
	switch k {
	case "checked", "disabled", "selected", "hidden", "required", "readonly", "open", "multiple", "autofocus":
		return true
	}
	return false
}
