package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/editor/automation"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Scratch data belongs to the inspector. Querying or adjusting it never
// creates history or changes the terrain visible to a game or a save.
type pointDraft struct {
	Open                      bool
	Label, Channel            string
	Subpriority, Index, Layer int
	Bounds                    mt.PointBounds
	Strength                  matrix.Float
	Channels                  []string
	Rows                      []automation.TerrainPCGRow
	revision, serial          uint64
}

func newPointDraft() pointDraft {
	return pointDraft{Open: true, Strength: 1, Subpriority: 10, Label: "Points", Bounds: mt.PointBounds{Min: matrix.Vec3{-1, -1, -1}, Max: matrix.Vec3{1, 1, 1}}}
}

func (d *pointDraft) stale(s *mt.Session) bool {
	return len(d.Rows) > 0 && (d.revision != s.Revision || d.Layer != s.Active+1)
}

func (d *pointDraft) inspect(s *mt.Session) automation.Args {
	out := automation.Args{"open": d.Open, "label": d.Label, "subpriority": d.Subpriority, "min": d.Bounds.Min, "max": d.Bounds.Max,
		"channels": slices.Clone(d.Channels), "strength": d.Strength, "channel": d.Channel, "count": len(d.Rows), "index": d.Index,
		"layer": d.Layer, "stale": d.stale(s), "serial": d.serial}
	if d.Index > 0 {
		out["row"] = d.Rows[d.Index-1].Clone()
	}
	return out
}

// Load a stored writer using its original query. Earlier files only stored
// samples, so use the smallest inclusive box around the source points.
func (d *pointDraft) load(s *mt.Session, index int) error {
	layer := s.Layer(s.Active)
	if layer == nil || index < 0 || index >= len(layer.Operations) {
		return errors.New("select a generated operation first")
	}
	op := layer.Operations[index]
	if op.Tool != "pcgWrite" && op.PCGGroup == "" {
		return errors.New("select a generated operation first")
	}
	d.Label, d.Subpriority, d.Rows, d.Channels, d.Channel = op.PCGGroup, op.Subpriority, nil, nil, ""
	if d.Label == "" {
		d.Label = op.Label
	}
	d.Strength = 1
	if op.Tool == "pcgWrite" {
		d.Strength = op.Strength
		channels := map[string]bool{}
		for i, row := range op.CloneSettings().PointWrites {
			d.Rows = append(d.Rows, automation.TerrainPCGRow{TerrainPoint: row})
			if i == 0 {
				d.Bounds = mt.PointBounds{Min: row.Source, Max: row.Source}
			}
			d.Bounds.Min = matrix.Vec3Min(d.Bounds.Min, row.Source)
			d.Bounds.Max = matrix.Vec3Max(d.Bounds.Max, row.Source)
			for k := range row.Weights {
				channels[k] = true
			}
		}
		if op.PointBounds != nil {
			d.Bounds = *op.PointBounds
		}
		d.Channels = slices.Sorted(maps.Keys(channels))
		if len(d.Channels) > 0 {
			d.Channel = d.Channels[0]
		}
	} else {
		for _, p := range layer.Operations {
			if p.PCGGroup != op.PCGGroup {
				continue
			}
			switch {
			case p.UsesInstanceCenters():
				for _, pos := range p.Points {
					d.Rows = append(d.Rows, automation.TerrainPCGRow{TerrainPoint: mt.TerrainPoint{Position: pos}})
				}
			case p.Tool == "mesh":
				r := automation.TerrainPCGRow{TerrainPoint: mt.TerrainPoint{Position: p.Center}, Rotation: &p.Rotation}
				if p.Scale != (matrix.Vec3{}) {
					r.Scale = &p.Scale
				}
				d.Rows = append(d.Rows, r)
			}
		}
	}
	if len(d.Rows) == 0 {
		return errors.New("no points in this group")
	}
	d.Index = 1
	return nil
}

func (d *pointDraft) query(s *mt.Session, action string) error {
	layer, priority := s.Active+1, &d.Subpriority
	if action == "queryFinal" {
		layer, priority = 0, nil
	}
	if action == "queryLayer" {
		priority = nil
	}
	m, err := s.MeshAt(layer, 0, priority)
	if err != nil {
		return err
	}
	rows, err := m.QueryPoints(d.Bounds.Min, d.Bounds.Max, d.Channels)
	if err != nil {
		return err
	}
	d.Rows, d.Index = make([]automation.TerrainPCGRow, len(rows)), 0
	for i, row := range rows {
		d.Rows[i].TerrainPoint = row
	}
	if len(rows) > 0 {
		d.Index = 1
	}
	return nil
}

func pointVector(v []matrix.Float) (matrix.Vec3, error) {
	if len(v) == 3 {
		p := matrix.Vec3(v)
		if !p.IsNaN() && !p.IsInf(0) {
			return p, nil
		}
	}
	return matrix.Vec3{}, errors.New("enter three finite numbers for X Y Z")
}

// Work on a detached draft until the entire request has succeeded.
func (w *Workspace) editPoints(in automation.TerrainPCGInput) error {
	if w.preview != nil || w.session.Stroking() {
		return errors.New("finish the terrain preview or stroke first")
	}
	s, d := w.session, w.pcg
	if d.serial == 0 || in.Action == "reset" {
		d = newPointDraft()
	}
	d.Open = true
	if in.Label != nil {
		d.Label = *in.Label
	}
	if in.Subpriority != nil {
		d.Subpriority = *in.Subpriority
	}
	if in.Strength != nil {
		if !(*in.Strength >= 0 && *in.Strength <= 1) {
			return errors.New("choose a strength in [0,1]")
		}
		d.Strength = *in.Strength
	}
	if in.Channels != nil {
		d.Channels = slices.Clone(in.Channels)
		if len(d.Channels) > 0 {
			d.Channel = d.Channels[0]
		}
	}
	if in.Channel != nil {
		d.Channel = *in.Channel
	}
	for key, v := range map[string][]matrix.Float{"min": in.Min, "max": in.Max, "position": in.Position, "rotation": in.Rotation, "scale": in.Scale, "offset": in.Offset} {
		if v == nil {
			continue
		}
		p, err := pointVector(v)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if key == "min" {
			d.Bounds.Min = p
		}
		if key == "max" {
			d.Bounds.Max = p
		}
		if key == "scale" && (p.X() == 0 || p.Y() == 0 || p.Z() == 0) {
			return errors.New("use nonzero scales")
		}
	}
	switch in.Action {
	case "load", "query", "queryLayer", "queryFinal":
		if in.Action == "load" {
			if err := d.load(s, w.operation); err != nil {
				return err
			}
		} else if err := d.query(s, in.Action); err != nil {
			return err
		}
		d.Layer, d.revision = s.Active+1, s.Revision
	case "add":
		if d.stale(s) {
			return errors.New("reload, query or reset this point batch first")
		}
		if len(d.Rows) >= 4096 {
			return errors.New("use at most 4096 points")
		}
		d.Layer, d.revision = s.Active+1, s.Revision
		d.Rows = append(slices.Clip(d.Rows), automation.TerrainPCGRow{TerrainPoint: mt.TerrainPoint{Position: w.op.Center}})
		d.Index = len(d.Rows)
	case "remove":
		if d.Index <= 0 {
			return errors.New("select a point first")
		}
		d.Rows = slices.Delete(slices.Clone(d.Rows), d.Index-1, d.Index)
		d.Index = min(d.Index, len(d.Rows))
	case "", "reset", "inherit", "dropWeight":
	default:
		return errors.New("unknown PCG point action")
	}
	if in.Index != nil {
		if *in.Index < 1 || *in.Index > len(d.Rows) {
			return errors.New("choose an existing point number")
		}
		d.Index = *in.Index
	}
	if in.Weight != nil && !(*in.Weight >= 0 && *in.Weight <= 1) {
		return errors.New("enter a weight in [0,1]")
	}
	if (in.Weight != nil || in.Action == "dropWeight") && strings.TrimSpace(d.Channel) == "" {
		return errors.New("enter a weight channel name")
	}
	if in.Position != nil || in.Weight != nil || in.Rotation != nil || in.Scale != nil || in.Offset != nil || in.Action == "inherit" || in.Action == "dropWeight" {
		if d.Index == 0 {
			return errors.New("query or add a point first")
		}
		d.Rows = slices.Clone(d.Rows)
		for i := range d.Rows {
			if !in.All && in.Offset == nil && d.Index != i+1 {
				continue
			}
			row := &d.Rows[i]
			if in.Position != nil {
				row.Position = matrix.Vec3(in.Position)
			}
			if in.Offset != nil {
				row.Position = row.Position.Add(matrix.Vec3(in.Offset))
			}
			if row.Position.IsInf(0) || row.Position.IsNaN() {
				return errors.New("point position overflow")
			}
			if in.Weight != nil || in.Action == "dropWeight" {
				row.Weights = maps.Clone(row.Weights)
				if in.Action == "dropWeight" {
					delete(row.Weights, d.Channel)
				} else {
					if row.Weights == nil {
						row.Weights = map[string]matrix.Float{}
					}
					row.Weights[d.Channel] = *in.Weight
					if len(row.Weights) > 128 {
						return errors.New("use at most 128 weight channels")
					}
				}
			}
			if in.Action == "inherit" {
				row.Rotation, row.Scale = nil, nil
			}
			if in.Rotation != nil {
				v := matrix.Vec3(in.Rotation)
				row.Rotation = &v
			}
			if in.Scale != nil {
				v := matrix.Vec3(in.Scale)
				row.Scale = &v
			}
		}
	}
	d.serial = w.pcg.serial + 1
	w.pcg = d
	w.showPCG()
	w.status(w.messages().FormatLabel("editor.terrain.input.staged", "{count} PCG points staged. Write or spawn to commit.", localization.Args{"count": len(d.Rows)}))
	return nil
}

func (w *Workspace) commitPoints(action string) error {
	if w.preview != nil || w.session.Stroking() {
		return errors.New("finish the terrain preview or stroke first")
	}
	s, d := w.session, &w.pcg
	if d.stale(s) {
		return errors.New("the source layer changed, reload or query these points again")
	}
	if len(d.Rows) == 0 && action != "clearGroup" {
		return errors.New("query or add points first")
	}
	layer := s.Active + 1
	var err error
	switch action {
	case "writePoints":
		rows := make([]mt.TerrainPoint, len(d.Rows))
		for i, r := range d.Rows {
			rows[i] = r.TerrainPoint
		}
		err = s.WritePointsWithStrength(layer, d.Subpriority, d.Label, d.Bounds, rows, d.Strength)
	case "spawnPoints":
		op := w.op
		// A loaded mesh instance includes its own placement in Delta.
		// Remove it before using the settings as a group template.
		if op.Tool == "mesh" && !op.UsesInstanceCenters() && op.PCGGroup != "" {
			op.Delta = op.Delta.Subtract(op.Center)
		}
		op.Points, op.PCGGroup = nil, ""
		points := make([]mt.SpawnPoint, len(d.Rows))
		for i, r := range d.Rows {
			points[i] = mt.SpawnPoint{Position: r.Position, Rotation: r.Rotation, Scale: r.Scale}
		}
		err = s.SpawnPoints(layer, d.Subpriority, d.Label, op, points)
	case "clearGroup":
		err = s.ReplaceGenerated(layer, d.Subpriority, d.Label, nil)
	default:
		return errors.New("unknown PCG commit action")
	}
	if err != nil {
		return err
	}
	d.revision = s.Revision
	w.operation, w.loaded = -1, false
	for i, op := range s.Layer(s.Active).Operations {
		if op.PCGGroup == d.Label {
			w.operation = i
			break
		}
	}
	w.changed()
	w.status(w.messages().FormatLabel("editor.terrain.report.group", "Updated PCG group {name}.", localization.Args{"name": d.Label}))
	return nil
}

func (w *Workspace) showPCG() {
	d := &w.pcg
	w.show("pcgPanel", d.Open, "group")
	if !d.Open {
		w.label("pcgToggle", w.messages().Label("editor.terrain.pcgPoints", "PCG points"))
		return
	}
	w.label("pcgToggle", w.messages().Label("editor.terrain.hidePCGPoints", "Hide PCG points"))
	set := func(id string, value any) {
		w.el("pcg" + id).UI.ToInput().SetTextWithoutEvent(fieldText(reflect.ValueOf(value)))
	}
	set("Label", d.Label)
	set("Priority", d.Subpriority)
	set("Min", d.Bounds.Min)
	set("Max", d.Bounds.Max)
	set("Strength", d.Strength)
	set("Channels", strings.Join(d.Channels, ", "))
	w.label("pcgCount", w.messages().FormatLabel("editor.terrain.report.point", "Point {id} of {n}", localization.Args{"id": d.Index, "n": len(d.Rows)}))
	if d.stale(w.session) {
		w.label("pcgCount", w.messages().Label("editor.terrain.layerChangedQueryOrLoadAgain", "Layer changed · query or load again"))
	}
	w.show("pcgRow", d.Index > 0, "group")
	if d.Index == 0 {
		return
	}
	row := d.Rows[d.Index-1]
	set("Index", d.Index)
	set("Position", row.Position)
	set("Rotation", row.Rotation)
	set("Scale", row.Scale)
	set("Channel", d.Channel)
	set("Weight", "")
	if v, ok := row.Weights[d.Channel]; ok {
		set("Weight", v)
	}
	source := w.messages().Label("editor.terrain.input.spawn", "Spawn point")
	if row.Vertex > 0 {
		source = w.messages().FormatLabel("editor.terrain.input.point", "Vertex {id} · source {source} · normal {normal}", localization.Args{"id": row.Vertex, "source": fieldText(reflect.ValueOf(row.Source)), "normal": fieldText(reflect.ValueOf(row.Normal))})
	}
	w.label("pcgSource", source)
	w.el("pcgSource").SetAttribute("title", source)
	names := slices.Sorted(maps.Keys(row.Weights))
	list := w.el("pcgNames").UI.ToSelect()
	list.ClearOptions()
	list.AddOption(w.messages().Label("editor.terrain.weights", "Weights"), "")
	for _, name := range names {
		list.AddOption(name, name)
	}
	list.PickOptionWithoutEvent(0)
}

func (w *Workspace) pcgControl(e *document.Element) error {
	action := e.Attribute("data-action")
	var in automation.TerrainPCGInput
	var err error
	var vec matrix.Vec3
	var value matrix.Float
	var index int
	switch action {
	case "toggle":
		if w.pcg.Open {
			w.pcg.Open = false
			w.showPCG()
			return nil
		}
	case "writePoints", "spawnPoints", "clearGroup":
		return w.commitPoints(action)
	case "previous", "next":
		index = w.pcg.Index + 1
		if action == "previous" {
			index -= 2
		}
		in.Index = &index
	case "channelList":
		name := e.UI.ToSelect().Value()
		in.Channel = &name
	case "weightAll":
		weight, ok := w.pcg.Rows[w.pcg.Index-1].Weights[w.pcg.Channel]
		if !ok {
			return errors.New("set a weight on this point first")
		}
		in.Weight, in.All = &weight, true
	case "region":
		r := w.view.region
		if r == nil || r.bounds == nil {
			return errors.New("select a box preview region first")
		}
		in.Min, in.Max = r.bounds.Min[:], r.bounds.Max[:]
	case "min", "max", "position", "rotation", "scale", "offset":
		err = setValue(reflect.ValueOf(&vec).Elem(), e.UI.ToInput().Text())
		switch action {
		case "min":
			in.Min = vec[:]
		case "max":
			in.Max = vec[:]
		case "position":
			in.Position = vec[:]
		case "rotation":
			in.Rotation = vec[:]
		case "scale":
			in.Scale = vec[:]
		case "offset":
			in.Offset = vec[:]
		}
	case "strength", "weight":
		err = setValue(reflect.ValueOf(&value).Elem(), e.UI.ToInput().Text())
		if action == "strength" {
			in.Strength = &value
		} else {
			in.Weight = &value
		}
	case "priority", "index":
		err = setValue(reflect.ValueOf(&index).Elem(), e.UI.ToInput().Text())
		if action == "priority" {
			in.Subpriority = &index
		} else {
			in.Index = &index
		}
	case "label", "channel", "channels":
		text := strings.TrimSpace(e.UI.ToInput().Text())
		switch action {
		case "label":
			in.Label = &text
		case "channel":
			in.Channel = &text
		case "channels":
			in.Channels = []string{}
			for _, c := range strings.Split(text, ",") {
				if name := strings.TrimSpace(c); name != "" {
					in.Channels = append(in.Channels, name)
				}
			}
		}
	default:
		in.Action = action
	}
	if err != nil {
		return err
	}
	if err = w.editPoints(in); err == nil && action == "offset" {
		e.UI.ToInput().SetTextWithoutEvent("")
	}
	return err
}
