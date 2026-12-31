/******************************************************************************/
/* skin_animation_entity_data_renderer.go                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package data_binding_renderer

import (
	"strings"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	"kaijuengine.com/framework"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type skinAnimationGizmo struct {
	morph      framework.MorphPose
	anim       framework.SkinAnimation
	animations []kaiju_mesh.KaijuMeshAnimation
	joints     []kaiju_mesh.KaijuMeshJoint
	meshId     string
	animName   string
}

type SkinAnimationEntityDataRenderer struct {
	Skins    map[*editor_stage_manager.StageEntity]*skinAnimationGizmo
	updateId engine.UpdateId
}

func init() {
	AddRenderer(engine_entity_data_skin_animation.BindingKey(), &SkinAnimationEntityDataRenderer{
		Skins: make(map[*editor_stage_manager.StageEntity]*skinAnimationGizmo),
	})
}

func (c *SkinAnimationEntityDataRenderer) Attached(host *engine.Host, manager *editor_stage_manager.StageManager, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("SkinAnimationEntityDataRenderer.Attached").End()
	if !c.updateId.IsValid() {
		c.updateId = host.Updater.AddUpdate(c.update)
	}
	c.Skins[target] = &skinAnimationGizmo{}
	target.OnDestroy.Add(func() {
		c.Detatched(host, manager, target, data)
	})
	c.Update(host, target, data)
}

func (c *SkinAnimationEntityDataRenderer) Detatched(host *engine.Host, manager *editor_stage_manager.StageManager, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("SkinAnimationEntityDataRenderer.Detatched").End()
	if !target.IsDestroyed() {
		if g := c.Skins[target]; g != nil {
			g.restorePose(target)
		}
		if target.StageData.Mesh.HasMorphs() {
			_ = host.MeshCache().SetMorphWeights(target.StageData.Mesh, nil)
		}
	}
	delete(c.Skins, target)
}

func (c *SkinAnimationEntityDataRenderer) Show(host *engine.Host, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	// defer tracing.NewRegion("SkinAnimationEntityDataRenderer.Show").End()
}

func (c *SkinAnimationEntityDataRenderer) Hide(host *engine.Host, target *editor_stage_manager.StageEntity, _ *entity_data_binding.EntityDataEntry) {
	// defer tracing.NewRegion("SkinAnimationEntityDataRenderer.Hide").End()
}

func (g *skinAnimationGizmo) restorePose(target *editor_stage_manager.StageEntity) {
	if sd := target.StageData.ShaderData; sd != nil {
		g.anim.RestorePose(sd.SkinningHeader(), g.joints)
	}
}

func (c *SkinAnimationEntityDataRenderer) Update(host *engine.Host, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	g := c.Skins[target]
	if g == nil {
		return
	}
	mesh := target.StageData.Mesh
	values, _ := data.FieldValueByName("MorphWeights").([]framework.MorphWeight)
	g.morph = framework.NewMorphPose(host.MeshCache(), mesh, values)
	meshId := string(data.FieldValueByName("MeshId").(content_id.Mesh))
	if meshId == "" && mesh != nil {
		meshId = mesh.Key()
	}
	name := data.FieldValueByName("AnimName").(string)
	if meshId != g.meshId {
		g.animations = nil
		g.anim = framework.SkinAnimation{}
		if meshId == "" || !host.AssetDatabase().Exists(kaiju_mesh.ParseMeshRef(meshId).Asset) {
			return
		}
		km, err := kaiju_mesh.ReadMesh(meshId, host)
		if err != nil {
			return
		}
		if sd := target.StageData.ShaderData; sd != nil {
			if skin := sd.SkinningHeader(); skin != nil && !skin.HasBones() {
				framework.BindSkin(skin, km.Joints, &target.Transform, host.WorkGroup())
			}
		}
		g.animations = km.Animations
		g.joints = km.Joints
	} else if name != g.animName {
		g.restorePose(target)
	}
	if meshId != g.meshId || name != g.animName {
		g.anim = framework.SkinAnimation{}
		for i, label := range kaiju_mesh.ClipNames(g.animations) {
			if (name != "" && strings.EqualFold(name, label)) || (name == "" && !g.morph.Valid() && i == 0) {
				g.anim = framework.NewSkinAnimation(g.animations[i])
				break
			}
		}
	}
	g.meshId, g.animName = meshId, name
}

func (c *SkinAnimationEntityDataRenderer) update(deltaTime float64) {
	defer tracing.NewRegion("SkinAnimationEntityDataRenderer.update").End()
	for k, v := range c.Skins {
		if !k.IsActive() || len(v.animations) == 0 {
			continue
		}
		if k.StageData.ShaderData == nil || !v.anim.IsValid() || !k.StageData.ShaderData.IsInView() {
			continue
		}
		v.anim.Update(deltaTime)
		if skin := k.StageData.ShaderData.SkinningHeader(); skin != nil {
			v.anim.Apply(skin)
		}
		v.morph.Apply(&v.anim)
	}
}
