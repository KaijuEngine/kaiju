package sprite_workspace

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strconv"
	"uuid"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

// Only selection and preview state live here. Edits (including entire paint
// strokes) pass through SpriteEditor.Edit, like any other sprite change.
type rigEditor struct {
	layer, vertex, triangle, bone, mount, clip, pose int
	page                                             string
	pick                                             int
	painting, playing, hide, bind                    bool
	time                                             float64
	blend, add                                       int
	blendMix, addMix                                 matrix.Float
	stroke                                           *v.SpriteDocument
	source                                           *v.Rig
	evaluator                                        *v.RigEvaluator
	strength, radius                                 matrix.Float
}

func (w *Workspace) rigMode() bool { return w.mode == "geometry" || w.mode == "rig" }
func (w *Workspace) stopRigEdit() {
	s := &w.rig
	s.playing, s.painting, s.pick, s.stroke = false, false, 0, nil
	if w.rigMode() {
		w.view.drag = ""
		w.view.dirty = true
	}
}
func (w *Workspace) initRigFields() {
	for id, val := range map[string]any{"rigCols": 2, "rigRows": 2, "rigStrength": 0.8, "rigRadius": 12} {
		w.field(id, val)
	}
}
func (s *rigEditor) target(d *v.SpriteDocument, index int) (layer, region string) {
	if s.layer > 0 && s.layer <= len(d.Layers) {
		return d.Layers[s.layer-1].ID, ""
	}
	return "", d.Regions[index].ID
}
func (w *Workspace) rigImage() (image.Image, v.Frame, error) {
	var src image.Image = w.source
	if w.rig.layer == 0 {
		return src, w.doc.Regions[w.index].Frame, nil
	}
	l := w.doc.Layers[w.rig.layer-1]
	if l.Texture != "" && l.Texture != w.doc.Texture {
		if w.stack.images == nil {
			w.stack.images = map[string]image.Image{}
		}
		if src = w.stack.images[l.Texture]; src == nil {
			loaded, err := w.model.LayerImage(l.Texture)
			if err != nil {
				return nil, v.Frame{}, err
			}
			w.stack.images[l.Texture] = loaded
			src = loaded
		}
	}
	f, err := w.doc.LayerFrame(l, matrix.Vec2i{int32(src.Bounds().Dx()), int32(src.Bounds().Dy())})
	return src, f, err
}
func (w *Workspace) rigMesh(d *v.SpriteDocument) *v.RigMesh {
	m, _ := d.Rig.MeshFor(w.rig.target(d, w.index))
	return m
}
func (s *rigEditor) weight(m *v.RigMesh, bone string) matrix.Float {
	if s.vertex < len(m.Weights) {
		for _, b := range m.Weights[s.vertex] {
			if b.Bone == bone {
				return b.Weight
			}
		}
	}
	return 0
}
func (s *rigEditor) clamp(r *v.Rig, m *v.RigMesh) {
	capIndex := func(n, i int) int { return max(0, min(n-1, i)) }
	if m != nil {
		s.vertex = capIndex(len(m.Vertices), s.vertex)
		s.triangle = capIndex(len(m.Triangles)/3, s.triangle)
	} else {
		s.vertex = 0
		s.triangle = 0
	}
	s.bone = capIndex(len(r.Bones), s.bone)
	s.mount = capIndex(len(r.Attachments), s.mount)
	s.clip = capIndex(len(r.Clips), s.clip)
	s.pose = capIndex(len(r.Poses), s.pose)
	s.add = min(s.add, len(r.Clips))
	s.blend = min(s.blend, len(r.Clips))
	if len(r.Clips) > 0 {
		s.time = min(r.Clips[s.clip].Duration, s.time)
	} else {
		s.playing = false
		s.time = 0
	}
}
func boneNumber(r *v.Rig, id string) int {
	return 1 + slices.IndexFunc(r.Bones, func(b v.RigBone) bool { return b.ID == id })
}
func (w *Workspace) rigPoint(x, y string, p matrix.Vec2) { w.field(x, p[0]); w.field(y, p[1]) }
func (w *Workspace) refreshRig() {
	s, d := &w.rig, &w.doc
	if s.page == "" {
		s.page = "rigBones"
	}
	r := d.Rig
	if r == nil {
		r = &v.Rig{}
	}
	s.layer = min(s.layer, len(d.Layers))
	m := w.rigMesh(d)
	s.clamp(r, m)
	label := "Region / " + d.Regions[w.index].Name
	if s.layer > 0 {
		label = fmt.Sprintf("Layer %d / %s", s.layer, d.Layers[s.layer-1].Name)
	}
	w.text("rigTarget", label)
	w.active("rigRegion", s.layer == 0)
	geo := w.mode == "geometry"
	hasBones := len(r.Bones) > 0
	bones, weights, clips, poses := s.page == "rigBones", s.page == "rigWeights", s.page == "rigMotion", s.page == "rigPoses"
	for _, id := range []string{"rigBones", "rigWeights", "rigMotion", "rigPoses"} {
		w.active(id, id == s.page)
	}
	for id, show := range map[string]bool{
		"rigLayerPicker": len(d.Layers) > 0, "rigGeometry": geo, "rigPages": !geo, "rigGeometryEdit": geo,
		"rigVertexFields": m != nil && (geo || !bones), "rigBoneSelect": !geo, "rigSkeleton": !geo && bones && hasBones,
		"rigMountFields": len(r.Attachments) > 0, "rigSkin": !geo && weights, "rigClipFields": !geo && clips,
		"rigTimeline": len(r.Clips) > 0, "rigPoseFields": !geo && poses, "rigPoseEdit": len(r.Poses) > 0,
		"rigChannels": !geo && (clips && len(r.Clips) > 0 || poses && len(r.Poses) > 0),
	} {
		w.el(id).UI.SetVisibility(show)
	}
	w.el("rigGrid").UI.SetDisabled(m != nil)
	w.el("rigRemove").UI.SetDisabled(m == nil)
	if m != nil {
		w.text("rigVertexInfo", fmt.Sprintf("Vertex %d / %d", s.vertex+1, len(m.Vertices)))
		w.rigPoint("rigVX", "rigVY", m.Vertices[s.vertex])
		w.text("rigTriangleInfo", fmt.Sprintf("Triangle %d / %d", s.triangle+1, len(m.Triangles)/3))
		for i, id := range []string{"rigA", "rigB", "rigC"} {
			w.field(id, m.Triangles[s.triangle*3+i]+1)
		}
	}
	w.active("rigPick", s.pick > 0)
	if geo {
		return
	}
	label = "No bones"
	if hasBones {
		b := r.Bones[s.bone]
		label = fmt.Sprintf("%d / %d   %s", s.bone+1, len(r.Bones), b.Name)
		w.field("rigBoneName", b.Name)
		w.field("rigParent", boneNumber(r, b.Parent))
		w.rigPoint("rigPX", "rigPY", b.Pivot)
		w.rigPoint("rigEX", "rigEY", b.End)
		limits := [2]matrix.Float{-180, 180}
		if b.Limits != nil {
			limits = *b.Limits
		}
		w.rigPoint("rigMin", "rigMax", matrix.Vec2(limits))
		w.active("rigLimit", b.Limits != nil)
		ik := v.RigIK{Target: b.End, Chain: 1, Weight: 1}
		for _, a := range r.IK {
			if a.Bone == b.ID {
				ik = a
				break
			}
		}
		w.rigPoint("rigTX", "rigTY", ik.Target)
		w.field("rigLinks", ik.Chain)
		w.field("rigMix", ik.Weight)
		w.active("rigIK", ik.Bone != "")
		w.active("rigBend", ik.BendNegative)
		w.el("rigBend").UI.SetDisabled(ik.Bone == "")
	}
	w.text("rigBoneInfo", label)
	w.el("rigBoneDelete").UI.SetDisabled(!hasBones)
	label = "Attachments"
	if len(r.Attachments) > 0 {
		a := r.Attachments[s.mount]
		label = fmt.Sprintf("Point %d / %d", s.mount+1, len(r.Attachments))
		w.field("rigMountName", a.Name)
		w.field("rigMountBone", boneNumber(r, a.Bone))
		w.rigPoint("rigMX", "rigMY", a.Position)
	}
	w.text("rigMountInfo", label)
	w.el("rigMountDelete").UI.SetDisabled(len(r.Attachments) == 0)
	w.active("rigPaint", s.painting)
	label = "Add a mesh and bone"
	if hasBones && m != nil {
		label = fmt.Sprintf("Influence %.1f%%", 100*s.weight(m, r.Bones[s.bone].ID))
	}
	w.text("rigWeightInfo", label)
	for _, id := range []string{"rigPaint", "rigAuto", "rigNormalize", "rigSetWeight"} {
		w.el(id).UI.SetDisabled(!hasBones || m == nil)
	}
	w.refreshRigMotion(r, m)
}

func rigUUID() string { return uuid.NewV7().String() }

// A typed field reader keeps parse failures transactional across multi-field
// operations. Never pass unvalidated indices to mesh or track code.
type rigInput struct {
	get func(string) string
	err error
}

func (i *rigInput) integer(id string) int {
	n, err := strconv.ParseInt(i.get(id), 10, 32)
	if err != nil {
		i.err = errors.New("Enter a whole number.")
	}
	return int(n)
}
func (i *rigInput) number(id string) matrix.Float {
	n, err := strconv.ParseFloat(i.get(id), 32)
	if err != nil || n != n || n > 1e20 || n < -1e20 {
		i.err = errors.New("Enter a finite number.")
		return 0
	}
	return matrix.Float(n)
}
func (i *rigInput) point(x, y string) matrix.Vec2 { return matrix.Vec2{i.number(x), i.number(y)} }
func (i *rigInput) brush() (matrix.Float, matrix.Float, error) {
	a, r := i.number("rigStrength"), i.number("rigRadius")
	if a < 0 || a > 1 || r <= 0 {
		return 0, 0, errors.New("Use strength 0 to 1 and a positive brush radius.")
	}
	return a, r, i.err
}

func (w *Workspace) rigAction(e *document.Element) {
	if w.model == nil || w.preview != nil {
		return
	}
	id := e.Attribute("id")
	s := &w.rig
	switch id {
	case "geometry", "rig", "rigDone":
		if id == "rigDone" || w.mode == id {
			id = ""
		}
		w.changeMode(id)
		return
	}
	if !w.rigMode() {
		return
	}
	s.pick = 0
	switch id {
	case "rigBones", "rigWeights", "rigMotion", "rigPoses":
		w.stopRigEdit()
		s.page = id
		s.bind = false
	case "rigLayerPrev", "rigLayerNext", "rigRegion":
		w.stopRigEdit()
		n := len(w.doc.Layers)
		if id == "rigRegion" || n == 0 {
			s.layer = 0
		} else if id == "rigLayerPrev" {
			s.layer--
			if s.layer < 1 {
				s.layer = n
			}
		} else {
			s.layer = s.layer%n + 1
		}
		w.view.fit(w.canvasSize())
	case "rigPick":
		s.pick = 1
		w.status("Click three vertices, then Add or Replace. Escape cancels.")
	case "rigPaint":
		i := rigInput{get: w.input}
		strength, radius, err := i.brush()
		if err != nil && !s.painting {
			w.report(err)
			return
		}
		s.strength, s.radius = strength, radius
		s.painting = !s.painting
		if s.painting {
			w.status("Drag to set influence within the brush radius. Escape stops painting.")
		}
	case "rigBind":
		s.bind = !s.bind
		s.playing = false
	case "rigOverlay":
		s.hide = !s.hide
	case "rigPlay":
		s.playing = !s.playing
		if s.playing && s.time >= w.doc.Rig.Clips[s.clip].Duration {
			s.time = 0
		}
		s.bind = false
	default:
		s.playing = false
		before := *s
		d := w.model.Document()
		if d.Rig == nil {
			d.Rig = &v.Rig{}
		}
		r := d.Rig
		m := w.rigMesh(&d)
		for key, idx := range map[string]*int{"rigVertex": &s.vertex, "rigTriangle": &s.triangle, "rigBone": &s.bone, "rigMount": &s.mount, "rigClip": &s.clip, "rigPose": &s.pose} {
			if id == key+"Next" || id == key+"Prev" {
				n := map[string]int{"rigBone": len(r.Bones), "rigMount": len(r.Attachments), "rigClip": len(r.Clips), "rigPose": len(r.Poses)}[key]
				if m != nil && key == "rigVertex" {
					n = len(m.Vertices)
				}
				if m != nil && key == "rigTriangle" {
					n = len(m.Triangles) / 3
				}
				if n > 0 {
					step := 1
					if id == key+"Prev" {
						step = -1
					}
					*idx = (*idx + step + n) % n
				}
				if key == "rigClip" {
					s.time = 0
				}
				w.refreshRig()
				w.view.dirty = true
				return
			}
		}
		i := rigInput{get: w.input}
		var err error
		if id == "rigGrid" {
			_, f, e := w.rigImage()
			if e != nil {
				w.report(e)
				return
			}
			layer, region := s.target(&d, w.index)
			var grid v.RigMesh
			grid, err = v.NewRigGrid(rigUUID(), layer, region, matrix.Vec2{matrix.Float(f.Source[2]), matrix.Float(f.Source[3])}, i.integer("rigCols"), i.integer("rigRows"))
			if err == nil {
				r.Meshes = append(r.Meshes, grid)
			}
		} else if w.mode == "geometry" {
			err = s.geometry(r, m, id, &i)
		} else if s.page == "rigBones" || id == "rigBoneNew" || id == "rigBoneDelete" {
			err = s.skeleton(r, id, &i, matrix.Vec2FromArray(w.canvasSize()))
		} else if s.page == "rigWeights" && m != nil && len(r.Bones) > 0 {
			switch id {
			case "rigAuto":
				err = m.AutoWeight(r.Bones)
			case "rigSetWeight":
				err = m.Paint(s.vertex, r.Bones[s.bone].ID, i.number("rigStrength"))
			case "rigNormalize":
				err = m.Normalize()
			}
		} else {
			s.bind = false
			var preview bool
			preview, err = s.motion(r, m, id, &i)
			if preview && i.err == nil && err == nil {
				w.refreshRig()
				w.view.dirty = true
				return
			}
		}
		if i.err != nil {
			err = i.err
		}
		if err == nil {
			if len(r.Meshes)+len(r.Bones)+len(r.Attachments)+len(r.IK)+len(r.Clips)+len(r.Poses)+len(r.Parameters) == 0 {
				d.Rig = nil
			}
			err = w.model.Edit(d)
		}
		if err != nil {
			*s = before
			w.report(err)
			return
		}
		w.refresh()
		w.status("Edited rig. Save to publish changes.")
		return
	}
	w.refreshRig()
	w.view.dirty = true
}
