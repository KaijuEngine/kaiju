package motiondoc

import (
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"maps"
	"strings"
	"unicode/utf8"

	"kaijuengine.com/engine/motion"
	"kaijuengine.com/matrix"
)

// Document is the JSON-compatible source of a composition. Keep this value
// for editing and json.Marshal. A compiled Canvas can also contain Go closures
// and GPU resources which are not part of the document.
type Document map[string]any

// Decode reads a JSON object. Build validates the schema and binds parameters.
func Decode(data []byte) (Document, error) {
	if len(data) > 8<<20 || !utf8.Valid(data) {
		return nil, fmt.Errorf("motion document requires UTF-8 JSON up to 8 MiB")
	}
	var d Document
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	if d == nil {
		return nil, fmt.Errorf("expected motion document object")
	}
	if _, ok := d["version"]; ok && !jsontext.Value(data).IsValid() {
		return nil, fmt.Errorf("versioned motion documents require unique JSON keys and valid Unicode")
	}
	return d, nil
}

func (d Document) Build() (*motion.Canvas, error) { return Build(d) }

const (
	maxTracks  = 1024
	maxKeys    = 8192
	maxUnits   = 32
	maxSeconds = 86400
)

func (o *object) seconds(k string) float64 {
	if !o.has(k) {
		return 0
	}
	return o.numeric(k, o.take(k), 0, maxSeconds, false)
}

func (o *object) parameters() map[string]any {
	params := map[string]any{}
	if o.has("parameters") {
		raw := read(o.take("parameters"))
		if raw.err != nil {
			o.fail("parameters: %w", raw.err)
		}
		for k, v := range raw.fields {
			if k == "" || len(k) > 128 || !utf8.ValidString(k) {
				o.fail("invalid parameter name")
			}
			params[k] = o.numeric("parameters."+k, v, -1e6, 1e6, false)
		}
	}
	return params
}

func (b *builder) animation(o *object, params map[string]any) error {
	duration := o.seconds("duration")
	b.canvas.Timing(duration, o.flag("loop"), o.flag("pingPong"))
	if params == nil {
		params = o.parameters()
	}
	if o.has("tracks") {
		keys, units := 0, 0
		for i, raw := range o.list("tracks", maxTracks) {
			t := read(raw)
			id := t.str("target")
			s := b.ids[id]
			if s == nil {
				t.fail("unknown target %q", id)
			}
			track := b.track(t, params, maxKeys-keys)
			keys += len(track.Keyframes)
			if track.Unit != "" {
				units++
				if units > maxUnits {
					t.fail("exceeds %d typography tracks", maxUnits)
				}
			}
			if err := t.finish(); err != nil {
				return fmt.Errorf("tracks[%d]: %w", i+1, err)
			}
			s.Animate(track)
		}
	}
	if o.has("script") {
		if duration <= 0 {
			o.fail("script requires a positive duration")
		}
		var seed int
		if o.has("seed") {
			seed = o.integer("seed", 0, 1<<24)
		}
		// Exposed metadata must not mutate procedural frames after compilation.
		b.procedure(o.str("script"), seed, maps.Clone(params))
	}
	if err := o.finish(); err != nil {
		return err
	}
	return b.canvas.ValidateAnimation()
}

func (b *builder) track(o *object, params map[string]any, remaining int) motion.Track {
	t := motion.Track{Property: o.str("property"), Start: o.seconds("start")}
	if o.has("unit") {
		t.Unit = o.str("unit", "glyph", "word")
		t.Stagger = o.seconds("stagger")
		t.Reverse = o.flag("reverse")
	}
	if t.Property == "follow" {
		path := read(map[string]any{"commands": o.take("path")})
		t.Path = b.path(path, nil)
		if err := path.finish(); err != nil {
			o.fail("path: %w", err)
		}
		t.Orient = o.flag("orient")
	}
	if o.has("ease") {
		t.Ease = o.str("ease")
	}
	if !o.has("keyframes") {
		t.Duration = o.seconds("duration")
		t.From = o.value("from", params)
		t.To = o.value("to", params)
		return t
	}
	for i, raw := range o.list("keyframes", remaining) {
		k := read(raw)
		key := motion.Keyframe{Time: k.numeric("time", k.take("time"), 0, maxSeconds, false), Value: k.value("value", params)}
		if k.has("ease") {
			key.Ease = k.str("ease")
		}
		if err := k.finish(); err != nil {
			o.fail("keyframes[%d]: %w", i+1, err)
			break
		}
		t.Keyframes = append(t.Keyframes, key)
	}
	return t
}

func (o *object) value(field string, params map[string]any) any {
	raw := o.take(field)
	scalar := func(v any) float64 {
		if key, ok := v.(string); ok && strings.HasPrefix(key, "$") {
			var exists bool
			v, exists = params[key[1:]]
			if !exists {
				o.fail("unknown parameter %q", key)
			}
		}
		return o.numeric(field, v, -1e6, 1e6, false)
	}
	switch v := raw.(type) {
	case []any:
		if len(v) != 2 {
			o.fail("%s requires a pair", field)
			return nil
		}
		return matrix.Vec2{matrix.Float(scalar(v[0])), matrix.Float(scalar(v[1]))}
	case string:
		if !strings.HasPrefix(v, "$") {
			return o.color(field, v)
		}
	}
	return scalar(raw)
}
