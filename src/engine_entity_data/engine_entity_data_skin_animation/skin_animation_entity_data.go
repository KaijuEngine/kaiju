/******************************************************************************/
/* skin_animation_entity_data.go                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_skin_animation

import (
	"log/slog"
	"strings"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/framework"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

var bindingKey = pod.QualifiedNameForLayout(SkinAnimationEntityData{})

func init() {
	engine.RegisterEntityData(SkinAnimationEntityData{})
}

func BindingKey() string { return bindingKey }

type SkinAnimationEntityData struct {
	MeshId       content_id.Mesh         `tip:"Choose the mesh asset that supplies the skeleton and animation clips."`
	AnimName     string                  `options:"animations" tip:"Choose which clip from the selected mesh drives the skeleton."`
	MorphWeights []framework.MorphWeight `tip:"Named shape weights used when the selected clip has no weight channel. Clear the clip to edit the resting shape."`
}

type MeshSkinningAnimation struct {
	morph          framework.MorphPose
	anims          []kaiju_mesh.KaijuMeshAnimation
	joints         []kaiju_mesh.KaijuMeshJoint
	updateId       engine.UpdateId
	entity         weak.Pointer[engine.Entity]
	skin           weak.Pointer[rendering.SkinnedShaderDataHeader]
	shaderDataBase weak.Pointer[rendering.ShaderDataBase]
	current        framework.SkinAnimation
	isPlaying      bool
}

// Both the rest pose and clip player bind to the entity's mesh at Init.
func (SkinAnimationEntityData) RequiresMeshOnInit() bool { return true }

func (c SkinAnimationEntityData) player(e *engine.Entity, host *engine.Host) (*MeshSkinningAnimation, error) {
	var mesh *rendering.Mesh
	for _, v := range e.NamedData(kaiju_mesh.MorphMeshKey) {
		if m, ok := v.(*rendering.Mesh); ok {
			mesh = m
			break
		}
	}
	ref := string(c.MeshId)
	if ref == "" && mesh != nil {
		ref = mesh.Key()
	}
	km, err := kaiju_mesh.ReadMesh(ref, host)
	if err != nil {
		return nil, err
	}
	anim := &MeshSkinningAnimation{
		anims:  km.Animations,
		joints: km.Joints,
		entity: weak.Make(e),
		morph:  framework.NewMorphPose(host.MeshCache(), mesh, c.MorphWeights),
	}
	if c.AnimName != "" || mesh == nil {
		anim.SetAnimation(c.AnimName)
	}
	return anim, nil
}

// ApplyInitialPose samples a deterministic frame for editor captures without
// registering a live player or advancing the simulation.
func (c SkinAnimationEntityData) ApplyInitialPose(e *engine.Entity, host *engine.Host) error {
	a, err := c.player(e, host)
	if err != nil {
		return err
	}
	if a.isPlaying {
		a.current.Update(0)
		if sd := e.ShaderData(); sd != nil && sd.SkinningHeader() != nil {
			a.current.Apply(sd.SkinningHeader())
		}
		a.morph.Apply(&a.current)
	}
	return nil
}

func (c SkinAnimationEntityData) Init(e *engine.Entity, host *engine.Host) {
	anim, err := c.player(e, host)
	if err != nil {
		slog.Error("failed to deserialize kaiju mesh", "id", c.MeshId, "error", err)
		return
	}
	wh := weak.Make(host)
	e.OnDestroy.Add(func() {
		h := wh.Value()
		if h != nil {
			h.Updater.RemoveUpdate(&anim.updateId)
		}
	})
	e.AddNamedData(bindingKey, anim)
	// The shader data hasn't been assigned yet, wait until the next frame to setup
	host.RunNextFrame(func() { anim.setup(host) })
}

func (a *MeshSkinningAnimation) SetAnimation(name string) {
	a.current.RestorePose(a.skin.Value(), a.joints)
	a.current = framework.SkinAnimation{}
	a.morph.Reset()
	a.isPlaying = false
	if name == "" && a.morph.Valid() {
		return
	}
	for i, label := range kaiju_mesh.ClipNames(a.anims) {
		if name == "" || strings.EqualFold(label, name) {
			a.current = framework.NewSkinAnimation(a.anims[i])
			a.isPlaying = true
			return
		}
	}
}

func (a *MeshSkinningAnimation) setup(host *engine.Host) {
	e := a.entity.Value()
	if e == nil || e.IsDestroyed() || e.ShaderData() == nil {
		return
	}
	sd := e.ShaderData()
	skin := sd.SkinningHeader()
	a.skin = weak.Make(skin)
	a.shaderDataBase = weak.Make(sd.Base())
	if skin == nil && !a.morph.Valid() {
		e.RemoveNamedData(bindingKey, a)
		slog.Error("failed to find skinning shader data on entity for MeshSkinningAnimation", "entity", e.Id())
		return
	}
	if skin != nil && !skin.HasBones() {
		framework.BindSkin(skin, a.joints, &e.Transform, host.WorkGroup())
	}
	if !a.updateId.IsValid() {
		a.updateId = host.Updater.AddUpdate(a.update)
	}
}

func (a *MeshSkinningAnimation) update(deltaTime float64) {
	if !a.isPlaying {
		return
	}
	sd := a.shaderDataBase.Value()
	skin := a.skin.Value()
	if sd == nil || !sd.IsInView() {
		return
	}
	a.current.Update(deltaTime)
	if skin != nil {
		a.current.Apply(skin)
	}
	a.morph.Apply(&a.current)
}
