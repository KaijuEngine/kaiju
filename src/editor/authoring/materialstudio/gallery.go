// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// Branch metadata is cheap to list. Identical material documents are stored
// once, even if several experiments share their starting point.
type Branch struct {
	Name        string      `json:"name"`
	Parent      string      `json:"parent,omitempty"`
	Description string      `json:"description,omitempty"`
	Origin      string      `json:"origin"`
	Base        string      `json:"base"`
	Revision    string      `json:"revision"`
	Recipe      *Generation `json:"recipe,omitempty"`
}
type Gallery struct {
	Version  int              `json:"version"`
	Asset    string           `json:"asset"`
	Branches []Branch         `json:"branches"`
	Sources  map[string]State `json:"sources"`
}

func (g Gallery) Find(name string) (Branch, error) {
	for _, b := range g.Branches {
		if b.Name == name {
			return b, nil
		}
	}
	return Branch{}, fmt.Errorf("unknown branch %q", name)
}
func (g *Gallery) Fork(b Branch, base, current State) error {
	if strings.TrimSpace(b.Name) == "" || strings.TrimSpace(b.Name) != b.Name || len(b.Name) > 128 || len(b.Description) > 2048 {
		return errors.New("choose a branch name of 1..128 bytes and description up to 2048 bytes")
	}
	if _, err := g.Find(b.Name); err == nil {
		return fmt.Errorf("branch %q already exists", b.Name)
	}
	if b.Parent != "" {
		p, err := g.Find(b.Parent)
		if err != nil {
			return err
		}
		base = g.Sources[p.Revision]
	}
	if err := ValidateSource(base); err != nil {
		return err
	}
	if err := ValidateSource(current); err != nil {
		return err
	}
	b.Base, b.Revision = Revision(base), Revision(current)
	if b.Base == "" || b.Revision == "" {
		return errors.New("invalid material snapshot")
	}
	if g.Sources == nil {
		g.Sources = map[string]State{}
	}
	g.Sources[b.Base] = base.Clone()
	g.Sources[b.Revision] = current.Clone()
	g.Branches = append(g.Branches, b)
	return nil
}

// BranchReview is the same three-way merge for artist and automation proposals.
type BranchReview struct {
	Changes   []Change `json:"changes"`
	Proposed  []Change `json:"proposed"`
	Available []string `json:"available"`
	Conflicts []string `json:"conflicts"`
}

func Review(base, local, proposal State) BranchReview {
	r := BranchReview{Compare(local, proposal), Compare(base, proposal), []string{}, []string{}}
	edited, offered := map[string]bool{}, map[string]bool{}
	for _, c := range Compare(base, local) {
		edited[c.Path] = true
	}
	for _, c := range r.Proposed {
		offered[c.Path] = true
	}
	for _, c := range r.Changes {
		if !offered[c.Path] {
			continue
		}
		if edited[c.Path] {
			r.Conflicts = append(r.Conflicts, c.Path)
		} else {
			r.Available = append(r.Available, c.Path)
		}
	}
	return r
}
func (r BranchReview) Merge(local, proposal State, paths []string, locks []Lock) (State, error) {
	if paths == nil {
		if len(r.Conflicts) > 0 {
			return State{}, fmt.Errorf("material conflicts at %v, select nonconflicting paths", r.Conflicts)
		}
		paths = r.Available
	}
	if len(paths) == 0 {
		return State{}, errors.New("no changes selected")
	}
	for _, p := range paths {
		if slices.Contains(r.Conflicts, p) {
			return State{}, fmt.Errorf("material conflict at %s", p)
		}
		if !slices.Contains(r.Available, p) {
			return State{}, fmt.Errorf("not a proposed change: %s", p)
		}
	}
	return Accept(local, proposal, paths, locks)
}

// Transplant clones one editable layer, including its mask and any referenced
// shader declarations. Unrelated layers and the original base stay behind.
func Transplant(s, donor State, layer string, locks []Lock) (State, error) {
	if layer == "" {
		return State{}, errors.New("select an effect to copy")
	}
	out := s.clone()
	if err := appendEffects(&out.Doc, donor.clone().Doc, layer); err != nil {
		return State{}, err
	}
	layers := Layers(out.Doc)
	if len(layers) == 0 {
		return State{}, errors.New("effect lost during copy")
	}
	id := layers[len(layers)-1].ID
	for _, m := range donor.clone().Masks {
		if m.Layer == layer {
			m.Layer = id
			out.Masks = append(out.Masks, m)
		}
	}
	for _, l := range donor.clone().Lighting {
		if l.Layer == layer {
			l.Layer = id
			out.Lighting = append(out.Lighting, l)
		}
	}
	return checkedEdit(s, out, locks)
}

type Generation struct {
	Seed    int64                      `json:"seed"`
	Ranges  map[string][2]matrix.Float `json:"ranges,omitempty"`
	Protect []Lock                     `json:"protect,omitempty"`
}

func (g Generation) Generate(s State, locks []Lock) (State, error) {
	protectedParams := map[string]bool{}
	all := append(slices.Clone(locks), g.Protect...)
	for _, l := range slices.Concat(s.Protections, all) {
		values, err := protected(s, l)
		if err != nil {
			return State{}, err
		}
		for k := range values {
			if k.Kind == "parameter" {
				protectedParams[k.ID] = true
			}
		}
	}
	for id, r := range g.Ranges {
		p := Parameter(&s.Doc, id)
		if p == nil || p.Type != materials.Float || len(p.Default) != 1 || !(r[0] < r[1]) || (p.Range != nil && (r[0] < p.Range[0] || r[1] > p.Range[1])) {
			return State{}, fmt.Errorf("invalid generation range for %q", id)
		}
	}
	rng := rand.New(rand.NewPCG(uint64(g.Seed), 0x4b61696a75))
	out := s.clone()
	count := 0
	for i := range out.Doc.Parameters {
		p := &out.Doc.Parameters[i]
		if protectedParams[p.ID] || p.Type != materials.Float || len(p.Default) != 1 {
			continue
		}
		bounds, ok := g.Ranges[p.ID]
		if !ok {
			if len(g.Ranges) > 0 || p.Range == nil {
				continue
			}
			bounds = [2]matrix.Float{p.Range[0], p.Range[1]}
		}
		p.Default[0] = bounds[0] + matrix.Float(rng.Float32())*(bounds[1]-bounds[0])
		count++
	}
	if count == 0 {
		return State{}, errors.New("choose at least one unprotected ranged scalar")
	}
	return checkedEdit(s, out, all)
}

func BlendControls(a, b State, weight matrix.Float, locks []Lock) (State, error) {
	if !(weight >= 0 && weight <= 1) {
		return State{}, errors.New("blend must be between 0 and 1")
	}
	out := a.clone()
	count := 0
	for i := range out.Doc.Parameters {
		p := &out.Doc.Parameters[i]
		q := Parameter(&b.Doc, p.ID)
		if q == nil || q.Type != p.Type || len(q.Default) != len(p.Default) || len(p.Default) == 0 {
			continue
		}
		switch p.Type {
		case materials.Float, materials.Color, materials.Vec2, materials.Vec3, materials.Vec4:
			for j, x := range p.Default {
				v := x + (q.Default[j]-x)*weight
				if p.Range != nil {
					v = matrix.Clamp(v, p.Range[0], p.Range[1])
				}
				p.Default[j] = v
			}
			count++
		}
	}
	if count == 0 {
		return State{}, errors.New("no compatible numeric controls")
	}
	return checkedEdit(a, out, locks)
}
