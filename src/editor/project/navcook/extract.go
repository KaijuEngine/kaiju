// Package navcook snapshots the authored Stage without constructing a running
// world or depending on the renderer. The same snapshot drives preview and cook.
package navcook

import (
	"fmt"
	"maps"
	"reflect"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents"
	data "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type Input struct {
	Agents         []agents.Agent
	Source         nav.Source
	Profiles       []nav.Profile
	SectorSize     int
	DefaultProfile string
	Silhouettes    map[string]agents.Silhouette
	Owners         map[string]agents.Pose
	Water          engine.NavigationWaterField
	routes         map[string]route
}

type route struct {
	profile string
	stops   nav.Itinerary
}

type node struct {
	desc                      *stages.EntityDescription
	world                     matrix.Mat4
	position, rotation, scale matrix.Vec3
	components                []any
	body                      *physics.Box3DBodyEntityData
}

func (n node) box() nav.Box {
	return nav.Box{Center: nav.PositionFromVec3(n.position), Rotation: nav.PositionFromVec3(n.rotation), Half: nav.PositionFromVec3(matrix.Vec3Abs(n.scale).Scale(.5))}
}

type snapshot struct {
	*Input
	read     func(string) ([]byte, error)
	meshes   map[string]kaiju_mesh.KaijuMeshSet
	nodes    map[string]*node
	ordered  []*node
	settings *data.NavigationSettings
}

var layouts = func() map[string]reflect.Type {
	out := map[string]reflect.Type{}
	for _, v := range append(data.Bindings(), physics.Box3DBodyEntityData{}) {
		t := reflect.TypeOf(v)
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		out[pod.QualifiedNameForLayout(reflect.Zero(t).Interface())] = t
	}
	return out
}()

// Decode components through the same migrations and field defaults as Stage.Load.
func decode(b stages.EntityDataBinding, t reflect.Type) (any, error) {
	schema, err := go_binding.RegisteredSchema(b.RegistraionKey, t)
	if err != nil {
		return nil, err
	}
	v, err := go_binding.DefaultsFor(schema, t)
	if err != nil {
		return nil, err
	}
	fields, err := schema.Migrate(b.Version, b.Fields)
	if err != nil {
		return nil, err
	}
	for k, x := range fields {
		if err := engine.TrySetEntityDataValue(go_binding.FieldValue(v, k), x); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
	}
	return v.Interface(), nil
}

func enabled(entities []stages.EntityDescription) bool {
	for i := range entities {
		e := &entities[i]
		for _, b := range e.DataBinding {
			if _, ok := layouts[b.RegistraionKey]; ok && b.RegistraionKey != physics.BindingKey() {
				return true
			}
		}
		if enabled(e.Children) {
			return true
		}
	}
	return false
}

// Extract reads the resolved hierarchy, including every instantiated template.
// No stage pointers or shared mesh buffers escape into Input.
func Extract(s stages.Stage, read func(string) ([]byte, error)) (*Input, error) {
	if !enabled(s.Entities) {
		return nil, nil
	}
	x := snapshot{Input: &Input{Silhouettes: map[string]agents.Silhouette{}, Owners: map[string]agents.Pose{}, routes: map[string]route{}}, read: read, meshes: map[string]kaiju_mesh.KaijuMeshSet{}, nodes: map[string]*node{}}
	if err := x.collect(s.Entities, nil); err != nil {
		return nil, err
	}
	if x.settings == nil {
		return nil, fmt.Errorf("add NavigationSettings to one Stage entity")
	}
	cfg := x.settings
	if cfg.SectorSize < 0 || cfg.SectorSize%nav.TileSize != 0 || cfg.Budget <= 0 {
		return nil, fmt.Errorf("navigation requires a positive budget and sector size divisible by %d", nav.TileSize)
	}
	x.SectorSize = cfg.SectorSize
	x.DefaultProfile = cfg.DefaultProfile
	if len(x.Profiles) == 0 {
		x.Profiles = []nav.Profile{data.DefaultProfile().Profile()}
	}
	profiles := map[string]bool{}
	for _, p := range x.Profiles {
		if err := p.Validate(); err != nil {
			return nil, err
		}
		if profiles[p.Name] {
			return nil, fmt.Errorf("duplicate navigation profile %q", p.Name)
		}
		profiles[p.Name] = true
	}
	if !profiles[x.DefaultProfile] {
		return nil, fmt.Errorf("unknown default navigation profile %q", x.DefaultProfile)
	}
	for _, n := range x.ordered {
		for _, c := range n.components {
			if err := x.append(n, c, profiles); err != nil {
				return nil, fmt.Errorf("entity %s (%s): %w", n.desc.Name, n.desc.Id, err)
			}
		}
	}
	return x.Input, nil
}

func (x *snapshot) collect(entities []stages.EntityDescription, parent *node) error {
	for i := range entities {
		d := &entities[i]
		if d.Id == "" || x.nodes[d.Id] != nil {
			return fmt.Errorf("navigation requires unique nonempty entity ids, got %q", d.Id)
		}
		n := &node{desc: d, world: matrix.Mat4Identity(), position: d.Position, rotation: d.Rotation, scale: d.Scale}
		n.world.Scale(d.Scale)
		n.world.Rotate(d.Rotation)
		n.world.Translate(d.Position)
		if parent != nil {
			n.world.MultiplyAssign(parent.world)
			// Stage.Load uses Transform.SetPosition, so the authored offset
			// is relative to the parent origin but expressed in world axes.
			n.position = parent.position.Add(d.Position)
			n.world.SetTranslation(n.position)
			n.rotation = n.world.ExtractRotation().ToEuler()
			n.scale = n.world.ExtractScale()
		}
		x.ordered = append(x.ordered, n)
		x.nodes[d.Id] = n
		seen := map[reflect.Type]bool{}
		for _, b := range d.DataBinding {
			t, ok := layouts[b.RegistraionKey]
			if !ok {
				continue
			}
			if seen[t] {
				return fmt.Errorf("entity %q has duplicate %s", d.Id, t.Name())
			}
			seen[t] = true
			c, err := decode(b, t)
			if err != nil {
				return fmt.Errorf("entity %q %s: %w", d.Id, t.Name(), err)
			}
			switch v := c.(type) {
			case data.NavigationSettings:
				if x.settings != nil {
					return fmt.Errorf("only one NavigationSettings component is allowed per Stage")
				}
				x.settings = &v
			case data.NavigationProfile:
				x.Profiles = append(x.Profiles, v.Profile())
			case physics.Box3DBodyEntityData:
				n.body = &v
			default:
				n.components = append(n.components, c)
			}
		}
		if err := x.collect(d.Children, n); err != nil {
			return err
		}
	}
	return nil
}

func (x *snapshot) append(n *node, c any, profiles map[string]bool) error {
	id := n.desc.Id
	mask := x.settings.LayerMask
	switch v := c.(type) {
	case data.NavigationSurface:
		if v.Layer&mask == 0 || v.Role == "ignore" {
			return nil
		}
		return x.surface(n, v)
	case data.NavigationWater:
		if v.Layer&mask == 0 {
			return nil
		}
		if !n.box().Valid() || !(v.Depth > 0) || matrix.Abs(n.rotation[0]) > .001 || matrix.Abs(n.rotation[2]) > .001 {
			return fmt.Errorf("water requires positive depth and horizontal XZ plane")
		}
		x.Water = append(x.Water, engine.NavigationWaterPlane{Center: n.position, Scale: matrix.Vec3Abs(n.scale), Yaw: float32(n.rotation[1]), Depth: v.Depth, Current: v.Current})
		a, b, c, d := matrix.Vec3{-.5, 0, -.5}, matrix.Vec3{-.5, 0, .5}, matrix.Vec3{.5, 0, .5}, matrix.Vec3{.5, 0, -.5}
		for _, f := range [][3]matrix.Vec3{{a, b, c}, {a, c, d}} {
			face := nav.Face{Area: nav.Swim, Depth: [3]float32{v.Depth, v.Depth, v.Depth}}
			for j, pt := range f {
				face.Points[j] = nav.PositionFromVec3(n.world.TransformPoint(pt))
			}
			x.Source.Faces = append(x.Source.Faces, face)
		}
	case data.NavigationCut:
		if v.Layer&mask == 0 {
			return nil
		}
		if !n.box().Valid() {
			return fmt.Errorf("invalid static cut")
		}
		x.Source.Cuts = append(x.Source.Cuts, n.box())
	case data.NavigationSilhouette:
		if !v.Included(mask) {
			return nil
		}
		if !n.box().Valid() || len(id) > 128 {
			return fmt.Errorf("invalid silhouette box or id")
		}
		box := n.box()
		local := agents.Pose{Position: box.Center, Rotation: box.Rotation, Scale: box.Half.Scale(2)}
		if v.Owner != "" {
			owner := x.nodes[string(v.Owner)]
			if owner == nil || owner == n || !owner.box().Valid() {
				return fmt.Errorf("invalid silhouette owner %q", v.Owner)
			}
			x.Owners[string(v.Owner)] = agents.Pose{Position: nav.PositionFromVec3(owner.position), Rotation: nav.PositionFromVec3(owner.rotation), Scale: nav.PositionFromVec3(owner.scale)}
			var err error
			local, err = x.Owners[string(v.Owner)].Relative(local)
			if err != nil {
				return err
			}
		}
		x.Silhouettes[id] = agents.Silhouette{Owner: string(v.Owner), Local: local, Box: box, Enabled: !v.Disabled, Blocking: !v.Disabled}
	case data.NavigationAgent:
		profile := v.Profile
		if profile == "" {
			profile = x.DefaultProfile
		}
		x.Agents = append(x.Agents, agents.Agent{ID: id, Profile: profile, Position: nav.PositionFromVec3(n.position.Add(v.FeetOffset))})
		if v.Profile != "" && !profiles[v.Profile] {
			return fmt.Errorf("unknown agent profile %q", v.Profile)
		}
		if v.Route != "" {
			dest := x.nodes[string(v.Route)]
			if dest == nil || !slices.ContainsFunc(dest.components, func(c any) bool { _, ok := c.(data.NavigationRoute); return ok }) {
				return fmt.Errorf("missing NavigationRoute on %q", v.Route)
			}
		}
	case data.NavigationLink:
		if v.Layer&mask == 0 {
			return nil
		}
		target := x.nodes[string(v.Target)]
		if target == nil || n == target {
			return fmt.Errorf("invalid NavigationLink target %q", v.Target)
		}
		link := nav.Link{Start: nav.PositionFromVec3(n.position), End: nav.PositionFromVec3(target.position), Radius: v.Radius, Bidirectional: v.Bidirectional}
		if err := link.Validate(); err != nil {
			return err
		}
		x.Source.Links = append(x.Source.Links, link)
	case data.NavigationRoute:
		if v.Profile == "" {
			v.Profile = x.DefaultProfile
		}
		if !profiles[v.Profile] {
			return fmt.Errorf("unknown route profile %q", v.Profile)
		}
		r := route{profile: v.Profile, stops: nav.Itinerary{Loop: v.Loop}}
		for _, child := range n.desc.Children {
			r.stops.Stops = append(r.stops.Stops, nav.Stop{ID: child.Id, Position: nav.PositionFromVec3(x.nodes[child.Id].position)})
		}
		if err := r.stops.Validate(); err != nil {
			return err
		}
		x.routes[id] = r
	}
	return nil
}

// ValidateMesh checks routes on the rest mesh. A closed door must never make
// an otherwise reachable authored route invalid.
func (in *Input) ValidateMesh(m *nav.Mesh) error {
	_, err := in.PreviewRoutes(m)
	return err
}

// PreviewRoutes validates the same rest mesh as a save and returns the
// projected routes per traversal profile for Stage visualization.
func (in *Input) PreviewRoutes(m *nav.Mesh) (map[string][]nav.BakedPath, error) {
	w, err := nav.Open(m, in.Water.Flow)
	if err != nil {
		return nil, err
	}
	var paths map[string][]nav.BakedPath
	if len(in.routes) > 0 {
		paths = make(map[string][]nav.BakedPath)
	}
	for _, id := range slices.Sorted(maps.Keys(in.routes)) {
		r := in.routes[id]
		path, err := w.BakePath(r.profile, r.stops)
		if err != nil {
			return paths, fmt.Errorf("route %s: %w", id, err)
		}
		paths[r.profile] = append(paths[r.profile], path)
	}
	return paths, w.ValidateLinks(in.Source.Links)
}

func (in *Input) Preview(m *nav.Mesh) (*nav.WorldMesh, error) {
	w, err := nav.Open(m, in.Water.Flow)
	if err != nil {
		return nil, err
	}
	for _, id := range slices.Sorted(maps.Keys(in.Silhouettes)) {
		s := in.Silhouettes[id]
		if err := w.SetSilhouette(id, s.Box, s.Blocking); err != nil {
			return nil, err
		}
	}
	return w, w.ApplyChanges()
}
