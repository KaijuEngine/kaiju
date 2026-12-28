// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// TerrainChannel describes a scalar in a section's linear weight maps.
// The list order is the build profile order, including any missing weights.
type TerrainChannel struct {
	Name      string `json:"name"`
	Texture   string `json:"texture"`
	Component string `json:"component"`
}

func TerrainChannels(names []string) []TerrainChannel {
	slots := make([]TerrainChannel, len(names))
	for i, name := range names {
		slots[i] = TerrainChannel{name, fmt.Sprintf("atlas%d", i/4), string("xyzw"[i%4])}
	}
	return slots
}

// AddTerrainSample expands a named weight into ordinary editable nodes.
// Both the palette and Lua patch path run it on a transactional draft. No
// module depends on the terrain document once these nodes have been added.
func AddTerrainSample(d *m.Document, names []string, source, id string, position *[2]matrix.Float) (string, error) {
	switch d.Domain {
	case m.DomainSurface, m.DomainUnlit, m.DomainLighting:
	default:
		return "", errors.New("terrain channels require a mesh surface graph")
	}
	if len(names) == 0 || len(names) > 24 {
		return "", errors.New("set 1 to 24 texture channels in Mesh Terrain first")
	}
	index := slices.Index(names, source)
	if index < 0 {
		return "", fmt.Errorf("terrain texture channel %q is absent from the current profile", source)
	}
	slots := TerrainChannels(names)
	slot := slots[index]
	g, err := OpenGraph(d, "")
	if err != nil {
		return "", err
	}
	if id != "" && g.Nodes[id] != nil {
		return "", fmt.Errorf("node %q already exists", id)
	}
	// Only the renderer's sampled texture names determine binding order.
	// Keep the atlas controls at the front in the inspector as well.
	first := make([]m.Parameter, 0, (len(names)+3)/4)
	for i := 0; i < len(names); i += 4 {
		key := slots[i].Texture
		if p := Parameter(d, key); p != nil {
			if p.Type != m.Texture2D {
				return "", fmt.Errorf("%q is already in use. Terrain maps need a linear texture2d parameter", key)
			}
			first = append(first, *p)
			continue
		}
		neutral, err := textures.EncodeLinearRGBA8(1, 1, []byte{0, 0, 0, 0})
		if err != nil {
			return "", err
		}
		first = append(first, m.Parameter{ID: key, Label: strings.Join(names[i:min(i+4, len(names))], ", "), Group: "Terrain", Type: m.Texture2D, Asset: textures.EmbedBaked(neutral)})
	}
	parameters := first
	for _, p := range d.Parameters {
		if !slices.ContainsFunc(first, func(q m.Parameter) bool { return p.ID == q.ID }) {
			parameters = append(parameters, p)
		}
	}
	d.Parameters = parameters
	filter := "filter"
	if p := Parameter(d, filter); p != nil && (p.Type != m.Sampler || !strings.EqualFold(p.Asset, "linear") && p.Asset != "") {
		filter = "terrainFilter"
		if p := Parameter(d, filter); p != nil && (p.Type != m.Sampler || !strings.EqualFold(p.Asset, "linear") && p.Asset != "") {
			return "", errors.New("terrainFilter is in use. Choose a linear sampler for terrain weights")
		}
	}
	if Parameter(d, filter) == nil {
		d.Parameters = append(d.Parameters, m.Parameter{ID: filter, Type: m.Sampler, Asset: "linear", Group: "Terrain"})
	}
	// Reuse compatible parameter references and sample subgraphs even if
	// an artist renamed their cards. Never retarget an existing wire.
	start := len(d.Nodes)
	input := func(want m.Node) string {
		for _, n := range d.Nodes {
			// An unrelated editable zero (for example, a metallic factor)
			// must not become the weight map's mip setting.
			if want.Op == "const" && !strings.HasPrefix(n.ID, want.ID) {
				continue
			}
			if n.Op == want.Op && n.Ref == want.Ref && n.Type == want.Type && slices.Equal(n.Args, want.Args) && slices.Equal(n.Value, want.Value) {
				return n.ID
			}
		}
		want.ID = nextGraphID(want.ID, func(k string) bool { return k == id || g.Nodes[k] != nil })
		// Only known leaf nodes and the fixed-arity texture sample occur
		// here. Reserve the ID immediately for subsequent helper nodes.
		g.Nodes[want.ID] = &want
		d.Nodes = append(d.Nodes, want)
		return want.ID
	}
	texture := input(m.Node{ID: slot.Texture, Op: "param", Ref: slot.Texture})
	sampler := input(m.Node{ID: filter, Op: "param", Ref: filter})
	uv := input(m.Apply("uv", "uv"))
	level := input(m.Constant("baseLevel", m.Float, 0))
	sample := input(m.Apply(slot.Texture+"Weights", "sample_level", texture, sampler, uv, level))
	if id == "" {
		id = fmt.Sprintf("terrainWeight%d", index)
	}
	result, err := g.Add(m.Node{ID: id, Label: source, Op: slot.Component, Args: []string{sample}}, "")
	if err != nil {
		return "", err
	}
	positionNewNodes(d, start, position)
	return result, nil
}

// Lay out only the inserted cards, leaving existing artist layout intact.
func positionNewNodes(d *m.Document, start int, position *[2]matrix.Float) {
	inserted := d.Nodes[start:]
	arrangeNodes(inserted)
	target := matrix.Vec2{472, 0}
	if position != nil {
		target = matrix.Vec2(*position)
	} else {
		for _, n := range d.Nodes[:start] {
			target[1] = max(target[1], n.Position[1]+440)
		}
	}
	offset := target.Subtract(matrix.Vec2(inserted[len(inserted)-1].Position))
	for i := range inserted {
		inserted[i].Position = matrix.Vec2(inserted[i].Position).Add(offset)
	}
}
