// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

type Budget struct {
	Instructions  int `json:"instructions"`
	Samples       int `json:"samples"`
	TextureMiB    int `json:"textureMiB"`
	InstanceBytes int `json:"instanceBytes"`
}
type Approval struct {
	Asset     string `json:"asset"`
	Source    string `json:"source"`
	Candidate string `json:"candidate"`
	Digest    string `json:"digest"`
}
type BakeRecipe struct {
	Kind       string                    `json:"kind"`
	Node       string                    `json:"node,omitempty"`
	Axis       string                    `json:"axis,omitempty"`
	Width      int                       `json:"width,omitempty"`
	Height     int                       `json:"height,omitempty"`
	Filter     string                    `json:"filter,omitempty"`
	Format     string                    `json:"format,omitempty"`
	Mesh       string                    `json:"mesh,omitempty"`
	Padding    *int                      `json:"padding,omitempty"`
	Clip       string                    `json:"clip,omitempty"`
	RootMotion bool                      `json:"rootMotion,omitempty"`
	LoopClip   bool                      `json:"loopClip,omitempty"`
	Origin     [2]int                    `json:"origin,omitzero"`
	Tiles      [2]int                    `json:"tiles,omitzero"`
	Time       *matrix.Float             `json:"time,omitempty"`
	Frames     int                       `json:"frames,omitempty"`
	FPS        matrix.Float              `json:"fps,omitempty"`
	Columns    int                       `json:"columns,omitempty"`
	Frozen     map[string][]matrix.Float `json:"frozen,omitempty"`
	Channels   []string                  `json:"channels,omitempty"`
	Layers     []string                  `json:"layers,omitempty"`
}
type QualitySettings struct {
	Budgets      map[string]Budget   `json:"budgets,omitempty"`
	Approved     map[string]Approval `json:"approved,omitempty"`
	Source       json.RawMessage     `json:"source,omitempty"`
	Recipe       *BakeRecipe         `json:"recipe,omitempty"`
	Dependencies map[string]string   `json:"dependencies,omitempty"`
}

func (r BakeRecipe) clone() *BakeRecipe {
	if r.Padding != nil {
		r.Padding = new(*r.Padding)
	}
	if r.Time != nil {
		r.Time = new(*r.Time)
	}
	r.Channels = slices.Clone(r.Channels)
	r.Layers = slices.Clone(r.Layers)
	r.Frozen = maps.Clone(r.Frozen)
	for k, v := range r.Frozen {
		r.Frozen[k] = slices.Clone(v)
	}
	return &r
}

func (q *QualitySettings) clone() *QualitySettings {
	if q == nil {
		return nil
	}
	copied := *q
	copied.Source = slices.Clone(q.Source)
	copied.Budgets = maps.Clone(q.Budgets)
	copied.Approved = maps.Clone(q.Approved)
	copied.Dependencies = maps.Clone(q.Dependencies)
	if q.Recipe != nil {
		copied.Recipe = q.Recipe.clone()
	}
	return &copied
}
func (s State) IsAlternative() bool { return s.Quality != nil && s.Quality.Recipe != nil }

func EmbeddedTexture(raw []byte) string {
	return textures.BakedPNG + base64.StdEncoding.EncodeToString(raw)
}
func EmbeddedPNG(key string) ([]byte, error) { return textures.EmbeddedPNG(key) }
func TextureID(key string) string            { return strings.TrimPrefix(key, textures.BakedData) }
func QualityRevision(s State) string {
	if s.Quality != nil {
		q := *s.Quality
		q.Approved = nil
		s.Quality = &q
		if len(q.Budgets) == 0 && len(q.Source) == 0 && q.Recipe == nil && len(q.Dependencies) == 0 {
			s.Quality = nil
		}
	}
	return Revision(s)
}
func Digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func (s State) Budget(profile string) (Budget, error) {
	var b Budget
	switch profile {
	case "Desktop":
		b = Budget{512, 16, 128, 256}
	case "Handheld":
		b = Budget{256, 8, 64, 192}
	case "Mobile":
		b = Budget{128, 4, 32, 128}
	default:
		return Budget{}, errors.New("choose Desktop, Handheld or Mobile")
	}
	if s.Quality != nil {
		if budget, ok := s.Quality.Budgets[profile]; ok {
			b = budget
		}
	}
	if b.Instructions < 1 || b.Samples < 0 || b.TextureMiB < 0 || b.InstanceBytes < 64 || b.TextureMiB > 65536 {
		return Budget{}, errors.New("invalid material budget")
	}
	return b, nil
}

func (s *State) SetBudget(profile string, b Budget) error {
	tmp := State{Quality: &QualitySettings{Budgets: map[string]Budget{profile: b}}}
	if _, err := tmp.Budget(profile); err != nil {
		return err
	}
	if s.Quality == nil {
		s.Quality = &QualitySettings{}
	}
	if s.Quality.Budgets == nil {
		s.Quality.Budgets = map[string]Budget{}
	}
	s.Quality.Budgets[profile] = b
	return nil
}
func CheckQuality(base, candidate State, locks []Lock) error {
	if err := ValidateSource(candidate); err != nil {
		return err
	}
	if base.Blend != candidate.Blend || base.TwoSided != candidate.TwoSided || base.Cutoff != candidate.Cutoff || base.Skinned != candidate.Skinned || base.Shadows != candidate.Shadows || base.PBR != candidate.PBR || base.Doc.Domain != candidate.Doc.Domain || !reflect.DeepEqual(base.Responses, candidate.Responses) {
		return errors.New("quality alternative changed the renderer or gameplay contract")
	}
	if err := CheckLocks(base, candidate, locks); err != nil {
		return err
	}
	a, err := m.Compile(base.Doc)
	if err != nil {
		return err
	}
	b, err := m.Compile(candidate.Doc)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(a.Reflection.Fields, b.Reflection.Fields) {
		return errors.New("quality alternative changed the exposed instance parameters")
	}
	live := map[string]bool{}
	for _, mod := range b.Modules {
		for _, ins := range mod.Instructions {
			if ins.Op == "param" {
				live[ins.Name] = true
			}
		}
	}
	for _, r := range base.Responses {
		for _, t := range r.Tracks {
			if !live[t.Parameter] {
				return fmt.Errorf("optimization would freeze gameplay parameter %s", t.Parameter)
			}
		}
	}
	if candidate.Quality != nil && len(candidate.Quality.Source) > 0 {
		var src State
		if json.Unmarshal(candidate.Quality.Source, &src) != nil || QualityRevision(src) != QualityRevision(base) {
			return errors.New("stale bake source, regenerate from current material")
		}
	}
	return nil
}
func (s *State) Approve(profile, asset string, raw []byte, candidate State, locks []Lock) error {
	if _, err := s.Budget(profile); err != nil {
		return err
	}
	if asset == "" {
		return errors.New("publish the quality candidate first")
	}
	if err := CheckQuality(*s, candidate, locks); err != nil {
		return err
	}
	if s.Quality == nil {
		s.Quality = &QualitySettings{}
	}
	if s.Quality.Approved == nil {
		s.Quality.Approved = map[string]Approval{}
	}
	s.Quality.Approved[profile] = Approval{Asset: asset, Source: QualityRevision(*s), Candidate: Revision(candidate), Digest: Digest(raw)}
	return nil
}
func (s State) SourceMaterial() (State, error) {
	if s.Quality == nil || len(s.Quality.Source) == 0 {
		return State{}, errors.New("material has no original bake source")
	}
	var base State
	if err := json.Unmarshal(s.Quality.Source, &base); err != nil {
		return State{}, err
	}
	base.Protections = slices.Clone(s.Protections)
	return base, ValidateSource(base)
}
func (s State) Candidate(recipe BakeRecipe, deps map[string]string, edit func(*State) error, locks []Lock) (State, error) {
	if s.Quality != nil && len(s.Quality.Source) > 0 {
		return State{}, errors.New("restore source before regenerating a baked alternative")
	}
	master := s.Clone()
	if master.Quality != nil {
		master.Quality.Approved = nil
	}
	raw, err := json.Marshal(master)
	if err != nil {
		return State{}, err
	}
	out := master.Clone()
	if out.Quality == nil {
		out.Quality = &QualitySettings{}
	}
	out.Quality.Recipe = recipe.clone()
	out.Quality.Dependencies = deps
	out.Quality.Source = raw
	if err := edit(&out); err != nil {
		return State{}, err
	}
	orig, err := m.Compile(master.Doc)
	if err != nil {
		return State{}, err
	}
	after, err := m.Compile(out.Doc)
	if err != nil {
		return State{}, err
	}
	for _, f := range orig.Reflection.Fields {
		if !slices.ContainsFunc(after.Reflection.Fields, func(field m.Field) bool { return field.Name == f.Name }) {
			p := Parameter(&out.Doc, f.Name)
			if p == nil {
				return State{}, fmt.Errorf("cannot remove %s from material contract", f.Name)
			}
			p.KeepBinding = true
		}
	}
	return out, CheckQuality(master, out, locks)
}
