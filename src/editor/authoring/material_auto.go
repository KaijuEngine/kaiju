// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"context"
	"errors"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/rendering/textures"
)

// OptimizeStudio compares independent edits against the same immutable source.
// The search never assumes a numeric input is safe to freeze.
func (d *Document) OptimizeStudio(ctx context.Context, s ms.State, profile string, locks []ms.Lock) (ms.State, error) {
	if s.IsAlternative() {
		return ms.State{}, errors.New("restore the original before optimizing again")
	}
	cost := func(state ms.State) (MaterialCost, error) {
		p, err := m.Compile(state.Doc)
		if err != nil {
			return MaterialCost{}, err
		}
		return d.MaterialProfile(state, p, profile, nil)
	}
	before, err := cost(s)
	if err != nil {
		return ms.State{}, err
	}
	var best ms.State
	var excess, savings float64
	for _, recipe := range d.autoRecipes(s, before, locks) {
		if err := ctx.Err(); err != nil {
			return ms.State{}, err
		}
		candidate, err := d.BakeStudio(ctx, s, recipe, locks)
		if err != nil {
			continue
		}
		c, err := cost(candidate)
		if err != nil || c.Slots > before.Slots || c.Traffic > before.Traffic || c.Instance > before.Instance ||
			c.Instructions > before.Instructions || c.Samples > before.Samples || c.Bytes > before.Bytes {
			continue
		}
		// Prioritize resolving the artist's budget overruns, then fractional
		// savings. Equal scores keep the first recipe in stable search order.
		var relief, gain float64
		for _, metric := range [][3]int64{
			{int64(before.Instructions), int64(c.Instructions), int64(before.Budget.Instructions)},
			{int64(before.Samples), int64(c.Samples), int64(before.Budget.Samples)},
			{before.Bytes, c.Bytes, int64(before.Budget.TextureMiB) << 20},
		} {
			old, next, limit := metric[0], metric[1], metric[2]
			if old > 0 {
				gain += float64(old-next) / float64(old)
				relief += float64(max(old, limit)-max(next, limit)) / float64(old)
			}
		}
		if relief > excess || relief == excess && gain > savings {
			best, excess, savings = candidate, relief, gain
		}
	}
	if err := ctx.Err(); err != nil {
		return ms.State{}, err
	}
	if !best.IsAlternative() {
		return ms.State{}, errors.New("no cheaper compatible alternative found within search limits; try an explicit recipe or review protected layers")
	}
	return best, nil
}

func (d *Document) autoRecipes(s ms.State, cost MaterialCost, locks []ms.Lock) []ms.BakeRecipe {
	locks = slices.Concat(s.Protections, locks)
	// Only raw, independently sampled data channels are safe to repack.
	// Never reinterpret a color texture's premultiplied RGB as straight data.
	data := map[string]ImageCost{}
	var sizes []ImageCost
	for _, t := range cost.Textures {
		p := ms.Parameter(&s.Doc, t.Parameter)
		if p == nil || strings.HasSuffix(t.Parameter, ".paint.texture") || t.Width < 2 || t.Height < 1 ||
			t.Width > 2048 || t.Height > 2048 ||
			slices.ContainsFunc(locks, func(lock ms.Lock) bool { return lock.Kind == "parameter" && lock.ID == t.Parameter }) ||
			(!textures.IsEmbeddedBaked(p.Asset) && !strings.HasPrefix(p.Asset, textures.BakedData)) {
			continue
		}
		if _, seen := data[t.Parameter]; seen {
			continue
		}
		if t.Storage == "r8" && !strings.HasPrefix(p.Asset, textures.BakedKTX) {
			// Grayscale PNG replicates RGB. Keep that swizzle when downsampling.
			t.Storage = "rgba8"
			if d != nil && d.Cache != nil && !textures.IsEmbeddedBaked(p.Asset) {
				if cc, err := d.Cache.Read(ms.TextureID(p.Asset)); err == nil && strings.HasSuffix(strings.ToLower(cc.Path), ".ktx") {
					t.Storage = "r8"
				}
			}
		}
		data[t.Parameter] = t
		sizes = append(sizes, t)
	}
	var recipes []ms.BakeRecipe
	type group struct {
		uv, filter, storage string
		width, height       int
	}
	var order []group
	channels := map[group][]string{}
	nodes := map[string]m.Node{}
	for _, n := range s.Doc.Nodes {
		nodes[n.ID] = n
	}
	for _, n := range s.Doc.Nodes {
		if len(n.Args) != 1 || !slices.Contains([]string{"x", "y", "z", "w"}, n.Op) {
			continue
		}
		sample := nodes[n.Args[0]]
		if sample.Op != "sample" || len(sample.Args) != 3 {
			continue
		}
		tex, sampler := nodes[sample.Args[0]], nodes[sample.Args[1]]
		t, ok := data[tex.Ref]
		filter := ms.Parameter(&s.Doc, sampler.Ref)
		if !ok || tex.Op != "param" || sampler.Op != "param" || filter == nil || t.Width*t.Height > 1024*1024 {
			continue
		}
		g := group{sample.Args[2], d.effectiveFilter(ms.Parameter(&s.Doc, tex.Ref).Asset, filter.Asset), t.Storage, t.Width, t.Height}
		if len(channels[g]) == 0 {
			order = append(order, g)
		}
		if len(channels[g]) < 4 {
			channels[g] = append(channels[g], n.ID)
		}
	}
	for _, g := range order {
		if len(channels[g]) >= 2 {
			format := "rgba8"
			switch {
			case strings.HasSuffix(g.storage, "32f"):
				format = "rgba32f"
			case strings.HasSuffix(g.storage, "16f"):
				format = "rgba16f"
				if len(channels[g]) == 2 {
					format = "rg16f"
				}
			case len(channels[g]) == 2:
				format = "rg8"
			}
			recipes = append(recipes, ms.BakeRecipe{Kind: "pack", Channels: channels[g], Width: g.width, Height: g.height, Filter: g.filter, Format: format})
			if len(recipes) == 2 {
				break
			}
		}
	}
	slices.SortStableFunc(sizes, func(a, b ImageCost) int { return int(b.Bytes - a.Bytes) })
	for _, t := range sizes[:min(2, len(sizes))] {
		recipes = append(recipes, ms.BakeRecipe{Kind: "resize", Node: t.Parameter, Width: max(2, t.Width/2), Height: max(1, t.Height/2), Format: t.Storage})
	}
	layers := ms.Layers(s.Doc)
	if slices.ContainsFunc(layers, func(l ms.Layer) bool { return l.Solo }) {
		return recipes
	}
	count := 0
	for _, l := range slices.Backward(layers) {
		if !l.Enabled || l.Mask != "" || slices.ContainsFunc(s.Lighting, func(c ms.LightingCurve) bool { return c.Layer == l.ID }) ||
			slices.ContainsFunc(locks, func(lock ms.Lock) bool { return lock.Kind == "layer" && lock.ID == l.ID }) {
			continue
		}
		recipes = append(recipes, ms.BakeRecipe{Kind: "optional", Layers: []string{l.ID}})
		count++
		if count == 4 {
			break
		}
	}
	return recipes
}
