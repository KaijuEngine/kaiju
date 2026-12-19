package authoring

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/systems/animation"
	anim "kaijuengine.com/engine_entity_data/engine_entity_data_animation"
	"kaijuengine.com/matrix"
)

type AnimationTarget struct {
	Slot   string           `json:"slot"`
	ID     string           `json:"id"`
	Name   string           `json:"name"`
	Fields []AnimationField `json:"fields"`
	Events []AnimationEvent `json:"events"`
}
type AnimationField struct {
	Channel animation.Track `json:"channel"`
	Value   float64         `json:"value"`
	Step    bool            `json:"step"`
}
type AnimationEvent struct {
	Component string   `json:"component"`
	Name      string   `json:"name"`
	Args      []string `json:"args"`
}

// AnimationScope visits only a single player's namespace, including bindings
// on child objects but excluding any nested animation players.
func animationScope(root *entity, fn func(*entity)) {
	var walk func(*entity)
	walk = func(e *entity) {
		if e != root && hasBinding(e, anim.PlayerBindingKey()) {
			return
		}
		fn(e)
		for i := range e.Children {
			walk(&e.Children[i])
		}
	}
	walk(root)
}
func hasBinding(e *entity, key string) bool {
	for _, b := range e.DataBinding {
		if b.RegistraionKey == key {
			return true
		}
	}
	return false
}

func (d *Document) AnimationLinks(owner string) (map[string]string, error) {
	l, err := d.find(owner)
	if err != nil {
		return nil, err
	}
	links := map[string]string{"": l.id()}
	animationScope(l.get(), func(e *entity) {
		for _, b := range e.DataBinding {
			if b.RegistraionKey == anim.TargetBindingKey() {
				slot := animation.NormalizeTarget(fmt.Sprint(b.Fields["Slot"]))
				if _, ok := links[slot]; ok {
					err = fmt.Errorf("duplicate or reserved target %q", slot)
					return
				}
				links[slot] = fmt.Sprint(b.Fields["Target"])
			}
		}
	})
	return links, err
}

// Empty owner lists the available Stage entities for the target picker.
func (d *Document) AnimationTargets(ctx context.Context, owner string) ([]AnimationTarget, error) {
	bindings, err := d.ComponentBindings(ctx)
	if err != nil {
		return nil, err
	}
	var out []AnimationTarget
	add := func(l *location, slot string) {
		e := l.get()
		t := AnimationTarget{Slot: slot, ID: e.Id, Name: e.Name}
		for i, v := range []matrix.Vec3{l.transform().LocalPosition(), e.Rotation, e.Scale} {
			for j, x := range v {
				t.Fields = append(t.Fields, AnimationField{animation.Track{Target: slot, Property: [3]string{"position", "rotation", "scale"}[i], Axis: string("xyz"[j])}, float64(x), false})
			}
		}
		for _, b := range e.DataBinding {
			s, err := bindings.ComponentSchema(b.RegistraionKey)
			if err != nil {
				continue
			}
			values, err := s.Migrate(b.Version, b.Fields)
			if err != nil {
				continue
			}
			for _, f := range s.Fields {
				if !f.Animate {
					continue
				}
				var v any
				if x, ok := values[f.Name]; ok {
					raw, _ := json.Marshal(x)
					json.Unmarshal(raw, &v)
				} else if f.Default != nil {
					json.Unmarshal(f.Default, &v)
				}
				axes := f.Kind.AnimationAxes()
				for i := 0; i < max(1, len(axes)); i++ {
					x := v
					axis := ""
					if axes != "" {
						axis = string(axes[i])
						if vs, ok := v.([]any); ok && len(vs) > i {
							x = vs[i]
						}
					}
					n, _ := x.(float64)
					if x == true {
						n = 1
					}
					t.Fields = append(t.Fields, AnimationField{animation.Track{Target: slot, Component: s.ID, Property: f.Name, Axis: axis, Mode: "absolute"}, n, f.Stepped()})
				}
			}
			for _, q := range s.Cues {
				ev := AnimationEvent{Component: s.ID, Name: q.Name}
				for _, arg := range q.Args {
					ev.Args = append(ev.Args, string(arg.Kind))
				}
				t.Events = append(t.Events, ev)
			}
		}
		out = append(out, t)
	}
	if owner == "" {
		visit(&d.Stage.Entities, nil, func(l *location) bool { add(l, ""); return ctx.Err() == nil })
		return out, ctx.Err()
	}
	links, err := d.AnimationLinks(owner)
	if err != nil {
		return nil, err
	}
	for _, slot := range slices.Sorted(maps.Keys(links)) {
		l, err := d.find(links[slot])
		if err != nil {
			return nil, err
		}
		add(l, slot)
	}
	return out, nil
}

// AssignAnimation is a Stage edit. Saving a clip never implicitly binds it.
func (d *Document) AssignAnimation(owner, assetID, name string, links ...map[string]string) error {
	next := d.Clone()
	l, err := next.find(owner)
	if err != nil {
		return err
	}
	root := l.get()
	if root.Locked {
		return fmt.Errorf("player is locked")
	}
	edit := func(e *entity, k string, fields args) error {
		if e.Locked {
			return fmt.Errorf("entity %q is locked", e.Name)
		}
		return next.editComponents(e, args{"components": args{k: fields}})
	}
	if !hasBinding(root, anim.PlayerBindingKey()) {
		if err := edit(root, "animationPlayer", args{"Default": name}); err != nil {
			return err
		}
	}
	put := func(kind, key, field, label string, fields args) error {
		var dst *entity
		animationScope(root, func(e *entity) {
			for _, b := range e.DataBinding {
				if b.RegistraionKey == key && fmt.Sprint(b.Fields[field]) == label {
					dst = e
				}
			}
		})
		if dst == nil {
			dst = root
			if hasBinding(root, key) {
				child, _ := newEntity("entity")
				child.Name = label + " binding"
				root.Children = append(root.Children, child)
				next.index = nil
				dst = &root.Children[len(root.Children)-1]
			}
		}
		return edit(dst, kind, fields)
	}
	if err := put("animationClip", anim.ClipBindingKey(), "Name", name, args{"Name": name, "Clip": assetID}); err != nil {
		return err
	}
	for _, set := range links {
		for _, slot := range slices.Sorted(maps.Keys(set)) {
			if animation.NormalizeTarget(slot) == "" {
				continue
			}
			if err := put("animationTarget", anim.TargetBindingKey(), "Slot", slot, args{"Slot": slot, "Target": set[slot]}); err != nil {
				return err
			}
		}
	}
	bindings, err := next.ComponentBindings(context.Background())
	if err != nil {
		return err
	}
	for _, issue := range project.StageAnimationIssues(next.Stage.ToMinimized(), bindings, project.LoadAnimations(next.Files, next.Cache)) {
		if issue.ID == root.Id {
			return fmt.Errorf("animation assignment: %s", issue.Message)
		}
	}
	*d = *next
	return nil
}

// SampleTransform applies a scalar channel to the reference local pose.
func SampleTransform(t animation.Track, sample float64, p, r, s *matrix.Vec3) {
	dst := p
	switch t.Property {
	case "rotation":
		dst = r
	case "scale":
		dst = s
	}
	i := strings.Index("xyz", t.Axis)
	if t.Mode != "absolute" {
		if t.Property == "scale" {
			sample *= float64(dst[i])
		} else {
			sample += float64(dst[i])
		}
	}
	dst[i] = matrix.Float(sample)
}

// AnimationAt builds a render-only snapshot. Convert all descendants back
// to Stage offsets after sampling local transforms, including unkeyed children.
func (d *Document) AnimationAt(ctx context.Context, owner string, m *animationdoc.Document, time float64, isolated bool, overrides ...map[string]string) (*Document, error) {
	links, err := d.AnimationLinks(owner)
	if err != nil {
		return nil, err
	}
	for _, set := range overrides {
		for slot, id := range set {
			if animation.NormalizeTarget(slot) == "" {
				continue
			}
			l, err := d.find(id)
			if err != nil {
				return nil, err
			}
			links[slot] = l.id()
		}
	}
	out := d.Clone()
	visible := map[string]bool{}
	tracks := map[string][]int{}
	for _, id := range links {
		visible[id] = true
	}
	for i, t := range m.Clip().Tracks {
		if !m.Enabled(i) {
			continue
		}
		id := links[t.Target]
		if id == "" {
			return nil, fmt.Errorf("unbound target %q", t.Target)
		}
		tracks[id] = append(tracks[id], i)
	}
	var walk func([]entity, *matrix.Transform, *matrix.Transform, bool)
	walk = func(list []entity, base, parent *matrix.Transform, show bool) {
		for i := range list {
			if err = ctx.Err(); err != nil {
				return
			}
			e := &list[i]
			ref := new(matrix.Transform)
			ref.SetupRawTransform()
			ref.SetParent(base)
			ref.SetPosition(e.Position)
			ref.SetRotation(e.Rotation)
			ref.SetScale(e.Scale)
			p := ref.LocalPosition()
			for _, j := range tracks[e.Id] {
				t := m.Clip().Tracks[j]
				if t.Component == "" {
					SampleTransform(t, m.Plan().Sample(j, time), &p, &e.Rotation, &e.Scale)
				}
			}
			tr := new(matrix.Transform)
			tr.SetupRawTransform()
			tr.SetParent(parent)
			tr.SetLocalPosition(p)
			tr.SetRotation(e.Rotation)
			tr.SetScale(e.Scale)
			e.Position = tr.Position()
			if isolated && !show && !visible[e.Id] {
				e.Mesh = ""
			}
			walk(e.Children, ref, tr, show || visible[e.Id])
			if err != nil {
				return
			}
		}
	}
	walk(out.Stage.Entities, nil, nil, false)
	return out, err
}
