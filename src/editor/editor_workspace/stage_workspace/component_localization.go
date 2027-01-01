package stage_workspace

import (
	"strings"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/localization"
)

// Match the declaring engine component, never an identically named project
// component. Keep the schema's own text as the standalone English fallback.
func engineComponent(g codegen.GeneratedType) bool {
	return g.Lua == nil && strings.HasPrefix(g.PkgPath, "kaijuengine.com/engine_entity_data/")
}

func engineFieldTip(m *localization.Messages, g codegen.GeneratedType, field, tip string) string {
	if !engineComponent(g) {
		return tip
	}
	switch g.Name + "." + field {
	case "AnimationPlayer.Default":
		return m.Label("editor.stage.help.AnimationPlayer.Default", tip)
	case "AnimationPlayer.Autoplay":
		return m.Label("editor.stage.help.AnimationPlayer.Autoplay", tip)
	case "AnimationPlayer.Speed":
		return m.Label("editor.stage.help.AnimationPlayer.Speed", tip)
	case "AnimationPlayer.Mode":
		return m.Label("editor.stage.help.AnimationPlayer.Mode", tip)
	case "AnimationPlayer.StartTime":
		return m.Label("editor.stage.help.AnimationPlayer.StartTime", tip)
	case "AnimationPlayer.RestoreOnStop":
		return m.Label("editor.stage.help.AnimationPlayer.RestoreOnStop", tip)
	case "AnimationPlayer.RestoreOnFinish":
		return m.Label("editor.stage.help.AnimationPlayer.RestoreOnFinish", tip)
	case "AnimationClip.Name":
		return m.Label("editor.stage.help.AnimationClip.Name", tip)
	case "AnimationClip.Clip":
		return m.Label("editor.stage.help.AnimationClip.Clip", tip)
	case "AnimationTarget.Slot":
		return m.Label("editor.stage.help.AnimationTarget.Slot", tip)
	case "AnimationTarget.Target":
		return m.Label("editor.stage.help.AnimationTarget.Target", tip)
	case "AnimationTarget.Component":
		return m.Label("editor.stage.help.AnimationTarget.Component", tip)
	case "PlayMusicEntityData.MusicId":
		return m.Label("editor.stage.help.PlayMusicEntityData.MusicId", tip)
	case "PlayMusicEntityData.Loop":
		return m.Label("editor.stage.help.PlayMusicEntityData.Loop", tip)
	case "PlayMusicEntityData.Volume", "PlaySoundEntityData.Volume":
		return m.Label("editor.stage.help.PlayMusicEntityData.Volume", tip)
	case "PlayMusicEntityData.Trigger", "PlaySoundEntityData.Trigger":
		return m.Label("editor.stage.help.PlayMusicEntityData.Trigger", tip)
	case "PlaySoundEntityData.SoundId":
		return m.Label("editor.stage.help.PlaySoundEntityData.SoundId", tip)
	case "PlaySoundEntityData.DelaySeconds":
		return m.Label("editor.stage.help.PlaySoundEntityData.DelaySeconds", tip)
	case "PlaySoundEntityData.Loop":
		return m.Label("editor.stage.help.PlaySoundEntityData.Loop", tip)
	case "PlaySoundEntityData.Radius":
		return m.Label("editor.stage.help.PlaySoundEntityData.Radius", tip)
	case "CameraEntityData.PixelPerfect":
		return m.Label("editor.stage.help.CameraEntityData.PixelPerfect", tip)
	case "CameraEntityData.ReferenceWidth":
		return m.Label("editor.stage.help.CameraEntityData.ReferenceWidth", tip)
	case "CameraEntityData.ReferenceHeight":
		return m.Label("editor.stage.help.CameraEntityData.ReferenceHeight", tip)
	case "CameraEntityData.PixelFraming":
		return m.Label("editor.stage.help.CameraEntityData.PixelFraming", tip)
	case "CameraEntityData.PixelSnapping":
		return m.Label("editor.stage.help.CameraEntityData.PixelSnapping", tip)
	case "CameraEntityData.Width":
		return m.Label("editor.stage.help.CameraEntityData.Width", tip)
	case "CameraEntityData.Height":
		return m.Label("editor.stage.help.CameraEntityData.Height", tip)
	case "CameraEntityData.FOV":
		return m.Label("editor.stage.help.CameraEntityData.FOV", tip)
	case "CameraEntityData.NearPlane":
		return m.Label("editor.stage.help.CameraEntityData.NearPlane", tip)
	case "CameraEntityData.FarPlane":
		return m.Label("editor.stage.help.CameraEntityData.FarPlane", tip)
	case "CameraEntityData.Type":
		return m.Label("editor.stage.help.CameraEntityData.Type", tip)
	case "CameraEntityData.IsMainCamera":
		return m.Label("editor.stage.help.CameraEntityData.IsMainCamera", tip)
	case "CameraEntityData.FitViewport":
		return m.Label("editor.stage.help.CameraEntityData.FitViewport", tip)
	case "StageReference.Role":
		return m.Label("editor.stage.help.StageReference.Role", tip)
	case "StageReference.Target":
		return m.Label("editor.stage.help.StageReference.Target", tip)
	case "StageReference.Many":
		return m.Label("editor.stage.help.StageReference.Many", tip)
	case "StageReference.Component":
		return m.Label("editor.stage.help.StageReference.Component", tip)
	case "StageReference.Trigger":
		return m.Label("editor.stage.help.StageReference.Trigger", tip)
	case "GIContribution.Mode":
		return m.Label("editor.stage.help.GIContribution.Mode", tip)
	case "GIVolume.Mode":
		return m.Label("editor.stage.help.GIVolume.Mode", tip)
	case "GIVolume.Size":
		return m.Label("editor.stage.help.GIVolume.Size", tip)
	case "GIVolume.Spacing":
		return m.Label("editor.stage.help.GIVolume.Spacing", tip)
	case "GIVolume.Enabled":
		return m.Label("editor.stage.help.GIVolume.Enabled", tip)
	case "LightEntityData.Ambient":
		return m.Label("editor.stage.help.LightEntityData.Ambient", tip)
	case "LightEntityData.Diffuse":
		return m.Label("editor.stage.help.LightEntityData.Diffuse", tip)
	case "LightEntityData.Specular":
		return m.Label("editor.stage.help.LightEntityData.Specular", tip)
	case "LightEntityData.Intensity":
		return m.Label("editor.stage.help.LightEntityData.Intensity", tip)
	case "LightEntityData.Constant":
		return m.Label("editor.stage.help.LightEntityData.Constant", tip)
	case "LightEntityData.Linear":
		return m.Label("editor.stage.help.LightEntityData.Linear", tip)
	case "LightEntityData.Quadratic":
		return m.Label("editor.stage.help.LightEntityData.Quadratic", tip)
	case "LightEntityData.Cutoff":
		return m.Label("editor.stage.help.LightEntityData.Cutoff", tip)
	case "LightEntityData.OuterCutoff":
		return m.Label("editor.stage.help.LightEntityData.OuterCutoff", tip)
	case "LightEntityData.Type":
		return m.Label("editor.stage.help.LightEntityData.Type", tip)
	case "LightEntityData.CastsShadows":
		return m.Label("editor.stage.help.LightEntityData.CastsShadows", tip)
	case "LightEntityData.Range":
		return m.Label("editor.stage.help.LightEntityData.Range", tip)
	case "LightEntityData.ShadowPriority":
		return m.Label("editor.stage.help.LightEntityData.ShadowPriority", tip)
	case "LightEntityData.BakeMode":
		return m.Label("editor.stage.help.LightEntityData.BakeMode", tip)
	case "MaterialResponse.Bindings":
		return m.Label("editor.stage.help.MaterialResponse.Bindings", tip)
	case "RVTVolume.HidePrimitives":
		return m.Label("editor.stage.help.RVTVolume.HidePrimitives", tip)
	case "RVTVolume.Asset":
		return m.Label("editor.stage.help.RVTVolume.Asset", tip)
	case "RVTVolume.Minimum":
		return m.Label("editor.stage.help.RVTVolume.Minimum", tip)
	case "RVTVolume.Maximum":
		return m.Label("editor.stage.help.RVTVolume.Maximum", tip)
	case "RVTVolume.Enabled":
		return m.Label("editor.stage.help.RVTVolume.Enabled", tip)
	case "SpatialMesh.Center":
		return m.Label("editor.stage.help.SpatialMesh.Center", tip)
	case "SpatialMesh.Radius":
		return m.Label("editor.stage.help.SpatialMesh.Radius", tip)
	case "SpatialMesh.Distance":
		return m.Label("editor.stage.help.SpatialMesh.Distance", tip)
	case "SpatialMesh.Source":
		return m.Label("editor.stage.help.SpatialMesh.Source", tip)
	case "SpatialMesh.HLODMesh":
		return m.Label("editor.stage.help.SpatialMesh.HLODMesh", tip)
	case "SpatialMesh.HLODDistance":
		return m.Label("editor.stage.help.SpatialMesh.HLODDistance", tip)
	case "SpatialMesh.HLODMembers":
		return m.Label("editor.stage.help.SpatialMesh.HLODMembers", tip)
	case "SpatialMesh.HLODSource":
		return m.Label("editor.stage.help.SpatialMesh.HLODSource", tip)
	case "SpatialMesh.HLODWeight1":
		return m.Label("editor.stage.help.SpatialMesh.HLODWeight1", tip)
	case "SpatialMesh.HLODWeight2":
		return m.Label("editor.stage.help.SpatialMesh.HLODWeight2", tip)
	case "SpatialMesh.HLODWeight3":
		return m.Label("editor.stage.help.SpatialMesh.HLODWeight3", tip)
	case "SpatialMesh.HLODWeight4":
		return m.Label("editor.stage.help.SpatialMesh.HLODWeight4", tip)
	case "SpatialMesh.HLODWeight5":
		return m.Label("editor.stage.help.SpatialMesh.HLODWeight5", tip)
	case "SpatialMesh.HLODWeight6":
		return m.Label("editor.stage.help.SpatialMesh.HLODWeight6", tip)
	case "SpatialMesh.HLOD2Mesh":
		return m.Label("editor.stage.help.SpatialMesh.HLOD2Mesh", tip)
	case "SpatialMesh.HLOD2Distance":
		return m.Label("editor.stage.help.SpatialMesh.HLOD2Distance", tip)
	case "SpatialMesh.HLOD2Members":
		return m.Label("editor.stage.help.SpatialMesh.HLOD2Members", tip)
	case "SpatialMesh.HLOD2Weight1":
		return m.Label("editor.stage.help.SpatialMesh.HLOD2Weight1", tip)
	case "SpatialMesh.HLOD2Weight2":
		return m.Label("editor.stage.help.SpatialMesh.HLOD2Weight2", tip)
	case "SpatialMesh.HLOD2Weight3":
		return m.Label("editor.stage.help.SpatialMesh.HLOD2Weight3", tip)
	case "SpatialMesh.HLOD2Weight4":
		return m.Label("editor.stage.help.SpatialMesh.HLOD2Weight4", tip)
	case "SpatialMesh.HLOD2Weight5":
		return m.Label("editor.stage.help.SpatialMesh.HLOD2Weight5", tip)
	case "SpatialMesh.HLOD2Weight6":
		return m.Label("editor.stage.help.SpatialMesh.HLOD2Weight6", tip)
	case "SpatialMesh.HLOD3Mesh":
		return m.Label("editor.stage.help.SpatialMesh.HLOD3Mesh", tip)
	case "SpatialMesh.HLOD3Distance":
		return m.Label("editor.stage.help.SpatialMesh.HLOD3Distance", tip)
	case "SpatialMesh.HLOD3Members":
		return m.Label("editor.stage.help.SpatialMesh.HLOD3Members", tip)
	case "SpatialMesh.HLOD3Weight1":
		return m.Label("editor.stage.help.SpatialMesh.HLOD3Weight1", tip)
	case "SpatialMesh.HLOD3Weight2":
		return m.Label("editor.stage.help.SpatialMesh.HLOD3Weight2", tip)
	case "SpatialMesh.HLOD3Weight3":
		return m.Label("editor.stage.help.SpatialMesh.HLOD3Weight3", tip)
	case "SpatialMesh.HLOD3Weight4":
		return m.Label("editor.stage.help.SpatialMesh.HLOD3Weight4", tip)
	case "SpatialMesh.HLOD3Weight5":
		return m.Label("editor.stage.help.SpatialMesh.HLOD3Weight5", tip)
	case "SpatialMesh.HLOD3Weight6":
		return m.Label("editor.stage.help.SpatialMesh.HLOD3Weight6", tip)
	case "SpatialMesh.HLOD4Mesh":
		return m.Label("editor.stage.help.SpatialMesh.HLOD4Mesh", tip)
	case "SpatialMesh.HLOD4Distance":
		return m.Label("editor.stage.help.SpatialMesh.HLOD4Distance", tip)
	case "SpatialMesh.HLOD4Members":
		return m.Label("editor.stage.help.SpatialMesh.HLOD4Members", tip)
	case "SpatialMesh.HLOD4Weight1":
		return m.Label("editor.stage.help.SpatialMesh.HLOD4Weight1", tip)
	case "SpatialMesh.HLOD4Weight2":
		return m.Label("editor.stage.help.SpatialMesh.HLOD4Weight2", tip)
	case "SpatialMesh.HLOD4Weight3":
		return m.Label("editor.stage.help.SpatialMesh.HLOD4Weight3", tip)
	case "SpatialMesh.HLOD4Weight4":
		return m.Label("editor.stage.help.SpatialMesh.HLOD4Weight4", tip)
	case "SpatialMesh.HLOD4Weight5":
		return m.Label("editor.stage.help.SpatialMesh.HLOD4Weight5", tip)
	case "SpatialMesh.HLOD4Weight6":
		return m.Label("editor.stage.help.SpatialMesh.HLOD4Weight6", tip)
	case "TerrainVT.GeneratedSource":
		return m.Label("editor.stage.help.TerrainVT.GeneratedSource", tip)
	case "TerrainVT.Asset":
		return m.Label("editor.stage.help.TerrainVT.Asset", tip)
	case "TerrainVT.WriterAsset2":
		return m.Label("editor.stage.help.TerrainVT.WriterAsset2", tip)
	case "TerrainVT.WriterAsset3":
		return m.Label("editor.stage.help.TerrainVT.WriterAsset3", tip)
	case "TerrainVT.WriterAsset4":
		return m.Label("editor.stage.help.TerrainVT.WriterAsset4", tip)
	case "TerrainVT.Volume":
		return m.Label("editor.stage.help.TerrainVT.Volume", tip)
	case "TerrainVT.Writer":
		return m.Label("editor.stage.help.TerrainVT.Writer", tip)
	case "TerrainVT.MainPass":
		return m.Label("editor.stage.help.TerrainVT.MainPass", tip)
	case "TerrainVT.SortPriority":
		return m.Label("editor.stage.help.TerrainVT.SortPriority", tip)
	case "TerrainVT.SkipMips":
		return m.Label("editor.stage.help.TerrainVT.SkipMips", tip)
	case "TerrainVT.MinCoverage":
		return m.Label("editor.stage.help.TerrainVT.MinCoverage", tip)
	case "TerrainVT.Receiver":
		return m.Label("editor.stage.help.TerrainVT.Receiver", tip)
	case "TerrainVT.Minimum":
		return m.Label("editor.stage.help.TerrainVT.Minimum", tip)
	case "TerrainVT.Maximum":
		return m.Label("editor.stage.help.TerrainVT.Maximum", tip)
	case "TerrainVT.Enabled":
		return m.Label("editor.stage.help.TerrainVT.Enabled", tip)
	case "MotionEntityData.Id":
		return m.Label("editor.stage.help.MotionEntityData.Id", tip)
	case "MotionEntityData.Autoplay":
		return m.Label("editor.stage.help.MotionEntityData.Autoplay", tip)
	case "MotionEntityData.Speed":
		return m.Label("editor.stage.help.MotionEntityData.Speed", tip)
	case "MotionEntityData.Mode":
		return m.Label("editor.stage.help.MotionEntityData.Mode", tip)
	case "MotionEntityData.StartTime":
		return m.Label("editor.stage.help.MotionEntityData.StartTime", tip)
	case "MotionEntityData.Output":
		return m.Label("editor.stage.help.MotionEntityData.Output", tip)
	case "MotionEntityData.Width":
		return m.Label("editor.stage.help.MotionEntityData.Width", tip)
	case "MotionEntityData.Height":
		return m.Label("editor.stage.help.MotionEntityData.Height", tip)
	case "MotionEntityData.Slot":
		return m.Label("editor.stage.help.MotionEntityData.Slot", tip)
	case "NavigationSettings.DefaultProfile":
		return m.Label("editor.stage.help.NavigationSettings.DefaultProfile", tip)
	case "NavigationSettings.SectorSize":
		return m.Label("editor.stage.help.NavigationSettings.SectorSize", tip)
	case "NavigationSettings.LayerMask":
		return m.Label("editor.stage.help.NavigationSettings.LayerMask", tip)
	case "NavigationSettings.Budget":
		return m.Label("editor.stage.help.NavigationSettings.Budget", tip)
	case "NavigationProfile.Name":
		return m.Label("editor.stage.help.NavigationProfile.Name", tip)
	case "NavigationProfile.Radius":
		return m.Label("editor.stage.help.NavigationProfile.Radius", tip)
	case "NavigationProfile.Height":
		return m.Label("editor.stage.help.NavigationProfile.Height", tip)
	case "NavigationProfile.Grade":
		return m.Label("editor.stage.help.NavigationProfile.Grade", tip)
	case "NavigationProfile.Step":
		return m.Label("editor.stage.help.NavigationProfile.Step", tip)
	case "NavigationProfile.Speed":
		return m.Label("editor.stage.help.NavigationProfile.Speed", tip)
	case "NavigationProfile.SwimSpeed":
		return m.Label("editor.stage.help.NavigationProfile.SwimSpeed", tip)
	case "NavigationSurface.Role":
		return m.Label("editor.stage.help.NavigationSurface.Role", tip)
	case "NavigationSurface.Source":
		return m.Label("editor.stage.help.NavigationSurface.Source", tip)
	case "NavigationSurface.Provider":
		return m.Label("editor.stage.help.NavigationSurface.Provider", tip)
	case "NavigationSurface.Layer", "NavigationLink.Layer":
		return m.Label("editor.stage.help.NavigationSurface.Layer", tip)
	case "NavigationCut.Layer":
		return m.Label("editor.stage.help.NavigationCut.Layer", tip)
	case "NavigationWater.Layer":
		return m.Label("editor.stage.help.NavigationWater.Layer", tip)
	case "NavigationWater.Depth":
		return m.Label("editor.stage.help.NavigationWater.Depth", tip)
	case "NavigationWater.Current":
		return m.Label("editor.stage.help.NavigationWater.Current", tip)
	case "NavigationSilhouette.Owner":
		return m.Label("editor.stage.help.NavigationSilhouette.Owner", tip)
	case "NavigationSilhouette.Disabled":
		return m.Label("editor.stage.help.NavigationSilhouette.Disabled", tip)
	case "NavigationSilhouette.Layer":
		return m.Label("editor.stage.help.NavigationSilhouette.Layer", tip)
	case "NavigationAgent.Profile":
		return m.Label("editor.stage.help.NavigationAgent.Profile", tip)
	case "NavigationAgent.FeetOffset":
		return m.Label("editor.stage.help.NavigationAgent.FeetOffset", tip)
	case "NavigationAgent.Collision":
		return m.Label("editor.stage.help.NavigationAgent.Collision", tip)
	case "NavigationAgent.Route":
		return m.Label("editor.stage.help.NavigationAgent.Route", tip)
	case "NavigationLink.Target":
		return m.Label("editor.stage.help.NavigationLink.Target", tip)
	case "NavigationLink.Radius":
		return m.Label("editor.stage.help.NavigationLink.Radius", tip)
	case "NavigationLink.Bidirectional":
		return m.Label("editor.stage.help.NavigationLink.Bidirectional", tip)
	case "NavigationRoute.Loop":
		return m.Label("editor.stage.help.NavigationRoute.Loop", tip)
	case "NavigationRoute.Profile":
		return m.Label("editor.stage.help.NavigationRoute.Profile", tip)
	case "Box3DBodyEntityData.AssetKey":
		return m.Label("editor.stage.help.Box3DBodyEntityData.AssetKey", tip)
	case "Box3DBodyEntityData.Extent":
		return m.Label("editor.stage.help.Box3DBodyEntityData.Extent", tip)
	case "Box3DBodyEntityData.BoxOffset":
		return m.Label("editor.stage.help.Box3DBodyEntityData.BoxOffset", tip)
	case "Box3DBodyEntityData.Radius":
		return m.Label("editor.stage.help.Box3DBodyEntityData.Radius", tip)
	case "Box3DBodyEntityData.Height":
		return m.Label("editor.stage.help.Box3DBodyEntityData.Height", tip)
	case "Box3DBodyEntityData.Shape":
		return m.Label("editor.stage.help.Box3DBodyEntityData.Shape", tip)
	case "Box3DBodyEntityData.BodyType":
		return m.Label("editor.stage.help.Box3DBodyEntityData.BodyType", tip)
	case "Box3DBodyEntityData.Density":
		return m.Label("editor.stage.help.Box3DBodyEntityData.Density", tip)
	case "Box3DBodyEntityData.Friction":
		return m.Label("editor.stage.help.Box3DBodyEntityData.Friction", tip)
	case "Box3DBodyEntityData.Restitution":
		return m.Label("editor.stage.help.Box3DBodyEntityData.Restitution", tip)
	case "Box3DBodyEntityData.IsSensor":
		return m.Label("editor.stage.help.Box3DBodyEntityData.IsSensor", tip)
	case "Box3DBodyEntityData.MeshSurfaces":
		return m.Label("editor.stage.help.Box3DBodyEntityData.MeshSurfaces", tip)
	case "Box3DBodyEntityData.GeneratedMeshSource":
		return m.Label("editor.stage.help.Box3DBodyEntityData.GeneratedMeshSource", tip)
	case "SkinAnimationEntityData.MeshId":
		return m.Label("editor.stage.help.SkinAnimationEntityData.MeshId", tip)
	case "SkinAnimationEntityData.AnimName":
		return m.Label("editor.stage.help.SkinAnimationEntityData.AnimName", tip)
	case "SkinAnimationEntityData.MorphWeights":
		return m.Label("editor.stage.help.SkinAnimationEntityData.MorphWeights", tip)
	case "SpriteEntityData.TextureId":
		return m.Label("editor.stage.help.SpriteEntityData.TextureId", tip)
	case "SpriteEntityData.SpriteKey":
		return m.Label("editor.stage.help.SpriteEntityData.SpriteKey", tip)
	case "SpriteEntityData.ClipName":
		return m.Label("editor.stage.help.SpriteEntityData.ClipName", tip)
	case "SpriteEntityData.FPS":
		return m.Label("editor.stage.help.SpriteEntityData.FPS", tip)
	case "SpriteEntityData.Loop":
		return m.Label("editor.stage.help.SpriteEntityData.Loop", tip)
	case "SpriteEntityData.AutoPlay":
		return m.Label("editor.stage.help.SpriteEntityData.AutoPlay", tip)
	case "SpriteEntityData.NineSlice":
		return m.Label("editor.stage.help.SpriteEntityData.NineSlice", tip)
	case "SpriteEntityData.Width":
		return m.Label("editor.stage.help.SpriteEntityData.Width", tip)
	case "SpriteEntityData.Height":
		return m.Label("editor.stage.help.SpriteEntityData.Height", tip)
	case "SpriteEntityData.PlaneXZ":
		return m.Label("editor.stage.help.SpriteEntityData.PlaneXZ", tip)
	case "SpriteEntityData.FlipX":
		return m.Label("editor.stage.help.SpriteEntityData.FlipX", tip)
	case "SpriteEntityData.FlipY":
		return m.Label("editor.stage.help.SpriteEntityData.FlipY", tip)
	case "SpriteEntityData.Color":
		return m.Label("editor.stage.help.SpriteEntityData.Color", tip)
	case "SpriteEntityData.RenderMode":
		return m.Label("editor.stage.help.SpriteEntityData.RenderMode", tip)
	case "TimelineEntityData.Clip":
		return m.Label("editor.stage.help.TimelineEntityData.Clip", tip)
	case "TweenTransformEntityData.Position":
		return m.Label("editor.stage.help.TweenTransformEntityData.Position", tip)
	case "TweenTransformEntityData.Rotation":
		return m.Label("editor.stage.help.TweenTransformEntityData.Rotation", tip)
	case "TweenTransformEntityData.Scale":
		return m.Label("editor.stage.help.TweenTransformEntityData.Scale", tip)
	case "TweenTransformEntityData.Repeat":
		return m.Label("editor.stage.help.TweenTransformEntityData.Repeat", tip)
	case "TweenTransformEntityData.Easing":
		return m.Label("editor.stage.help.TweenTransformEntityData.Easing", tip)
	case "TweenTransformEntityData.Time":
		return m.Label("editor.stage.help.TweenTransformEntityData.Time", tip)
	case "TweenTransformEntityData.Delay":
		return m.Label("editor.stage.help.TweenTransformEntityData.Delay", tip)
	case "TweenTransformEntityData.RepeatDelay":
		return m.Label("editor.stage.help.TweenTransformEntityData.RepeatDelay", tip)
	case "TweenTransformEntityData.RepeatCount":
		return m.Label("editor.stage.help.TweenTransformEntityData.RepeatCount", tip)
	case "TweenTransformEntityData.IsAbsolute":
		return m.Label("editor.stage.help.TweenTransformEntityData.IsAbsolute", tip)
	}
	return tip
}

func engineFieldLabel(m *localization.Messages, field, fallback string) string {
	switch field {
	case "Default":
		return m.Label("editor.vfx.default", fallback)
	case "Autoplay", "AutoPlay":
		return m.Label("editor.stage.field.Autoplay", fallback)
	case "Speed":
		return m.Label("editor.vfx.speed", fallback)
	case "Mode":
		return m.Label("editor.terrain.mode", fallback)
	case "StartTime":
		return m.Label("editor.stage.field.StartTime", fallback)
	case "RestoreOnStop":
		return m.Label("editor.stage.field.RestoreOnStop", fallback)
	case "RestoreOnFinish":
		return m.Label("editor.stage.field.RestoreOnFinish", fallback)
	case "Name":
		return m.Label("editor.vfx.name", fallback)
	case "Clip":
		return m.Label("editor.anim.clip", fallback)
	case "Slot":
		return m.Label("editor.studio.infoSlot", fallback)
	case "Target":
		return m.Label("editor.vfx.target", fallback)
	case "Component":
		return m.Label("editor.stage.field.Component", fallback)
	case "MusicId":
		return m.Label("editor.stage.field.MusicId", fallback)
	case "Loop":
		return m.Label("editor.vfx.loop", fallback)
	case "Volume":
		return m.Label("editor.vfx.volume", fallback)
	case "Trigger":
		return m.Label("editor.vfx.trigger", fallback)
	case "SoundId":
		return m.Label("editor.stage.field.SoundId", fallback)
	case "DelaySeconds":
		return m.Label("editor.stage.field.DelaySeconds", fallback)
	case "Radius":
		return m.Label("editor.vfx.radius", fallback)
	case "PixelPerfect":
		return m.Label("editor.stage.field.PixelPerfect", fallback)
	case "ReferenceWidth":
		return m.Label("editor.stage.field.ReferenceWidth", fallback)
	case "ReferenceHeight":
		return m.Label("editor.stage.field.ReferenceHeight", fallback)
	case "PixelFraming":
		return m.Label("editor.stage.field.PixelFraming", fallback)
	case "PixelSnapping":
		return m.Label("editor.stage.field.PixelSnapping", fallback)
	case "Width":
		return m.Label("editor.terrain.width", fallback)
	case "Height":
		return m.Label("editor.studio.height", fallback)
	case "FOV":
		return m.Label("editor.stage.field.FOV", fallback)
	case "NearPlane":
		return m.Label("editor.stage.field.NearPlane", fallback)
	case "FarPlane":
		return m.Label("editor.stage.field.FarPlane", fallback)
	case "Type":
		return m.Label("editor.studio.type", fallback)
	case "IsMainCamera":
		return m.Label("editor.stage.field.IsMainCamera", fallback)
	case "FitViewport":
		return m.Label("editor.stage.field.FitViewport", fallback)
	case "Role":
		return m.Label("editor.material.controls.role", fallback)
	case "Many":
		return m.Label("editor.stage.field.Many", fallback)
	case "Size":
		return m.Label("editor.vfx.size", fallback)
	case "Spacing":
		return m.Label("editor.vfx.spacing", fallback)
	case "Enabled":
		return m.Label("editor.settings.enabled", fallback)
	case "Ambient":
		return m.Label("editor.stage.field.Ambient", fallback)
	case "Diffuse":
		return m.Label("editor.terrain.diffuse", fallback)
	case "Specular":
		return m.Label("editor.stage.field.Specular", fallback)
	case "Intensity":
		return m.Label("editor.vfx.intensity", fallback)
	case "Constant":
		return m.Label("editor.terrain.constant", fallback)
	case "Linear":
		return m.Label("editor.vfx.linear", fallback)
	case "Quadratic":
		return m.Label("editor.motion.quadratic", fallback)
	case "Cutoff":
		return m.Label("editor.stage.field.Cutoff", fallback)
	case "OuterCutoff":
		return m.Label("editor.stage.field.OuterCutoff", fallback)
	case "CastsShadows":
		return m.Label("editor.stage.field.CastsShadows", fallback)
	case "Range":
		return m.Label("editor.vfx.range", fallback)
	case "ShadowPriority":
		return m.Label("editor.stage.field.ShadowPriority", fallback)
	case "BakeMode":
		return m.Label("editor.stage.field.BakeMode", fallback)
	case "Bindings":
		return m.Label("editor.studio.infoBindings", fallback)
	case "HidePrimitives":
		return m.Label("editor.stage.field.HidePrimitives", fallback)
	case "Asset":
		return m.Label("editor.timeline.asset", fallback)
	case "Minimum":
		return m.Label("editor.vfx.help.minimum", fallback)
	case "Maximum":
		return m.Label("editor.vfx.help.maximum", fallback)
	case "Center":
		return m.Label("editor.vfx.center", fallback)
	case "Distance":
		return m.Label("editor.terrain.distance", fallback)
	case "Source":
		return m.Label("editor.studio.termSource", fallback)
	case "HLODMesh":
		return m.Label("editor.stage.field.HLODMesh", fallback)
	case "HLODDistance":
		return m.Label("editor.stage.field.HLODDistance", fallback)
	case "HLODMembers":
		return m.Label("editor.stage.field.HLODMembers", fallback)
	case "HLODSource":
		return m.Label("editor.stage.field.HLODSource", fallback)
	case "HLODWeight1":
		return m.Label("editor.stage.field.HLODWeight1", fallback)
	case "HLODWeight2":
		return m.Label("editor.stage.field.HLODWeight2", fallback)
	case "HLODWeight3":
		return m.Label("editor.stage.field.HLODWeight3", fallback)
	case "HLODWeight4":
		return m.Label("editor.stage.field.HLODWeight4", fallback)
	case "HLODWeight5":
		return m.Label("editor.stage.field.HLODWeight5", fallback)
	case "HLODWeight6":
		return m.Label("editor.stage.field.HLODWeight6", fallback)
	case "HLOD2Mesh":
		return m.Label("editor.stage.field.HLOD2Mesh", fallback)
	case "HLOD2Distance":
		return m.Label("editor.stage.field.HLOD2Distance", fallback)
	case "HLOD2Members":
		return m.Label("editor.stage.field.HLOD2Members", fallback)
	case "HLOD2Weight1":
		return m.Label("editor.stage.field.HLOD2Weight1", fallback)
	case "HLOD2Weight2":
		return m.Label("editor.stage.field.HLOD2Weight2", fallback)
	case "HLOD2Weight3":
		return m.Label("editor.stage.field.HLOD2Weight3", fallback)
	case "HLOD2Weight4":
		return m.Label("editor.stage.field.HLOD2Weight4", fallback)
	case "HLOD2Weight5":
		return m.Label("editor.stage.field.HLOD2Weight5", fallback)
	case "HLOD2Weight6":
		return m.Label("editor.stage.field.HLOD2Weight6", fallback)
	case "HLOD3Mesh":
		return m.Label("editor.stage.field.HLOD3Mesh", fallback)
	case "HLOD3Distance":
		return m.Label("editor.stage.field.HLOD3Distance", fallback)
	case "HLOD3Members":
		return m.Label("editor.stage.field.HLOD3Members", fallback)
	case "HLOD3Weight1":
		return m.Label("editor.stage.field.HLOD3Weight1", fallback)
	case "HLOD3Weight2":
		return m.Label("editor.stage.field.HLOD3Weight2", fallback)
	case "HLOD3Weight3":
		return m.Label("editor.stage.field.HLOD3Weight3", fallback)
	case "HLOD3Weight4":
		return m.Label("editor.stage.field.HLOD3Weight4", fallback)
	case "HLOD3Weight5":
		return m.Label("editor.stage.field.HLOD3Weight5", fallback)
	case "HLOD3Weight6":
		return m.Label("editor.stage.field.HLOD3Weight6", fallback)
	case "HLOD4Mesh":
		return m.Label("editor.stage.field.HLOD4Mesh", fallback)
	case "HLOD4Distance":
		return m.Label("editor.stage.field.HLOD4Distance", fallback)
	case "HLOD4Members":
		return m.Label("editor.stage.field.HLOD4Members", fallback)
	case "HLOD4Weight1":
		return m.Label("editor.stage.field.HLOD4Weight1", fallback)
	case "HLOD4Weight2":
		return m.Label("editor.stage.field.HLOD4Weight2", fallback)
	case "HLOD4Weight3":
		return m.Label("editor.stage.field.HLOD4Weight3", fallback)
	case "HLOD4Weight4":
		return m.Label("editor.stage.field.HLOD4Weight4", fallback)
	case "HLOD4Weight5":
		return m.Label("editor.stage.field.HLOD4Weight5", fallback)
	case "HLOD4Weight6":
		return m.Label("editor.stage.field.HLOD4Weight6", fallback)
	case "GeneratedSource":
		return m.Label("editor.stage.field.GeneratedSource", fallback)
	case "WriterAsset2":
		return m.Label("editor.stage.field.WriterAsset2", fallback)
	case "WriterAsset3":
		return m.Label("editor.stage.field.WriterAsset3", fallback)
	case "WriterAsset4":
		return m.Label("editor.stage.field.WriterAsset4", fallback)
	case "Writer":
		return m.Label("editor.stage.field.Writer", fallback)
	case "MainPass":
		return m.Label("editor.stage.field.MainPass", fallback)
	case "SortPriority":
		return m.Label("editor.stage.field.SortPriority", fallback)
	case "SkipMips":
		return m.Label("editor.stage.field.SkipMips", fallback)
	case "MinCoverage":
		return m.Label("editor.stage.field.MinCoverage", fallback)
	case "Receiver":
		return m.Label("editor.stage.field.Receiver", fallback)
	case "Id":
		return m.Label("editor.stage.field.Id", fallback)
	case "Output":
		return m.Label("editor.terrain.output", fallback)
	case "DefaultProfile":
		return m.Label("editor.stage.field.DefaultProfile", fallback)
	case "SectorSize":
		return m.Label("editor.stage.field.SectorSize", fallback)
	case "LayerMask":
		return m.Label("editor.stage.field.LayerMask", fallback)
	case "Budget":
		return m.Label("editor.stage.field.Budget", fallback)
	case "Grade":
		return m.Label("editor.stage.field.Grade", fallback)
	case "Step":
		return m.Label("editor.stage.field.Step", fallback)
	case "SwimSpeed":
		return m.Label("editor.stage.field.SwimSpeed", fallback)
	case "Provider":
		return m.Label("editor.stage.field.Provider", fallback)
	case "Layer":
		return m.Label("editor.vfx.layer", fallback)
	case "Depth":
		return m.Label("editor.terrain.depth", fallback)
	case "Current":
		return m.Label("editor.stage.field.Current", fallback)
	case "Owner":
		return m.Label("editor.stage.field.Owner", fallback)
	case "Disabled":
		return m.Label("editor.content.disabled", fallback)
	case "Profile":
		return m.Label("editor.terrain.profile", fallback)
	case "FeetOffset":
		return m.Label("editor.stage.field.FeetOffset", fallback)
	case "Collision":
		return m.Label("editor.vfx.collision", fallback)
	case "Route":
		return m.Label("editor.stage.field.Route", fallback)
	case "Bidirectional":
		return m.Label("editor.stage.field.Bidirectional", fallback)
	case "AssetKey":
		return m.Label("editor.stage.field.AssetKey", fallback)
	case "Extent":
		return m.Label("editor.terrain.extent", fallback)
	case "BoxOffset":
		return m.Label("editor.stage.field.BoxOffset", fallback)
	case "Shape":
		return m.Label("editor.vfx.shape", fallback)
	case "BodyType":
		return m.Label("editor.stage.field.BodyType", fallback)
	case "Density":
		return m.Label("editor.vfx.density", fallback)
	case "Friction":
		return m.Label("editor.vfx.friction", fallback)
	case "Restitution":
		return m.Label("editor.vfx.restitution", fallback)
	case "IsSensor":
		return m.Label("editor.stage.field.IsSensor", fallback)
	case "MeshSurfaces":
		return m.Label("editor.stage.field.MeshSurfaces", fallback)
	case "GeneratedMeshSource":
		return m.Label("editor.stage.field.GeneratedMeshSource", fallback)
	case "MeshId":
		return m.Label("editor.stage.field.MeshId", fallback)
	case "AnimName":
		return m.Label("editor.stage.field.AnimName", fallback)
	case "MorphWeights":
		return m.Label("editor.stage.field.MorphWeights", fallback)
	case "TextureId":
		return m.Label("editor.stage.field.TextureId", fallback)
	case "SpriteKey":
		return m.Label("editor.stage.field.SpriteKey", fallback)
	case "ClipName":
		return m.Label("editor.stage.field.ClipName", fallback)
	case "FPS":
		return m.Label("editor.timeline.fps", fallback)
	case "NineSlice":
		return m.Label("editor.stage.field.NineSlice", fallback)
	case "PlaneXZ":
		return m.Label("editor.stage.field.PlaneXZ", fallback)
	case "FlipX":
		return m.Label("editor.stage.field.FlipX", fallback)
	case "FlipY":
		return m.Label("editor.stage.field.FlipY", fallback)
	case "Color":
		return m.Label("editor.vfx.color", fallback)
	case "RenderMode":
		return m.Label("editor.stage.field.RenderMode", fallback)
	case "Position":
		return m.Label("editor.terrain.position", fallback)
	case "Rotation":
		return m.Label("editor.terrain.rotation", fallback)
	case "Scale":
		return m.Label("editor.terrain.scale", fallback)
	case "Repeat":
		return m.Label("editor.studio.repeat", fallback)
	case "Easing":
		return m.Label("editor.stage.field.Easing", fallback)
	case "Time":
		return m.Label("editor.studio.time", fallback)
	case "Delay":
		return m.Label("editor.stage.field.Delay", fallback)
	case "RepeatDelay":
		return m.Label("editor.stage.field.RepeatDelay", fallback)
	case "RepeatCount":
		return m.Label("editor.stage.field.RepeatCount", fallback)
	case "IsAbsolute":
		return m.Label("editor.stage.field.IsAbsolute", fallback)
	case "ConnectedEntityId":
		return m.Label("editor.stage.field.ConnectedEntityId", fallback)
	case "LocalAnchorA":
		return m.Label("editor.stage.field.LocalAnchorA", fallback)
	case "TargetAnchorB":
		return m.Label("editor.stage.field.TargetAnchorB", fallback)
	case "FrameRotationA":
		return m.Label("editor.stage.field.FrameRotationA", fallback)
	case "FrameRotationB":
		return m.Label("editor.stage.field.FrameRotationB", fallback)
	case "ConstraintHertz":
		return m.Label("editor.stage.field.ConstraintHertz", fallback)
	case "ConstraintDampingRatio":
		return m.Label("editor.stage.field.ConstraintDampingRatio", fallback)
	case "ForceThreshold":
		return m.Label("editor.stage.field.ForceThreshold", fallback)
	case "TorqueThreshold":
		return m.Label("editor.stage.field.TorqueThreshold", fallback)
	case "CollideConnected":
		return m.Label("editor.stage.field.CollideConnected", fallback)
	case "Length":
		return m.Label("editor.stage.field.Length", fallback)
	case "EnableSpring":
		return m.Label("editor.stage.field.EnableSpring", fallback)
	case "LowerSpringForce":
		return m.Label("editor.stage.field.LowerSpringForce", fallback)
	case "UpperSpringForce":
		return m.Label("editor.stage.field.UpperSpringForce", fallback)
	case "Hertz":
		return m.Label("editor.stage.field.Hertz", fallback)
	case "DampingRatio":
		return m.Label("editor.stage.field.DampingRatio", fallback)
	case "EnableLimit":
		return m.Label("editor.stage.field.EnableLimit", fallback)
	case "MinLength":
		return m.Label("editor.stage.field.MinLength", fallback)
	case "MaxLength":
		return m.Label("editor.stage.field.MaxLength", fallback)
	case "EnableMotor":
		return m.Label("editor.stage.field.EnableMotor", fallback)
	case "MaxMotorForce":
		return m.Label("editor.stage.field.MaxMotorForce", fallback)
	case "MotorSpeed":
		return m.Label("editor.stage.field.MotorSpeed", fallback)
	case "LockLinearX":
		return m.Label("editor.stage.field.LockLinearX", fallback)
	case "LockLinearY":
		return m.Label("editor.stage.field.LockLinearY", fallback)
	case "LockLinearZ":
		return m.Label("editor.stage.field.LockLinearZ", fallback)
	case "LockAngularXY":
		return m.Label("editor.stage.field.LockAngularXY", fallback)
	case "LinearVelocity":
		return m.Label("editor.stage.field.LinearVelocity", fallback)
	case "MaxVelocityForce":
		return m.Label("editor.stage.field.MaxVelocityForce", fallback)
	case "AngularVelocityDegrees":
		return m.Label("editor.stage.field.AngularVelocityDegrees", fallback)
	case "MaxVelocityTorque":
		return m.Label("editor.stage.field.MaxVelocityTorque", fallback)
	case "LinearHertz":
		return m.Label("editor.stage.field.LinearHertz", fallback)
	case "LinearDampingRatio":
		return m.Label("editor.stage.field.LinearDampingRatio", fallback)
	case "MaxSpringForce":
		return m.Label("editor.stage.field.MaxSpringForce", fallback)
	case "AngularHertz":
		return m.Label("editor.stage.field.AngularHertz", fallback)
	case "AngularDampingRatio":
		return m.Label("editor.stage.field.AngularDampingRatio", fallback)
	case "MaxSpringTorque":
		return m.Label("editor.stage.field.MaxSpringTorque", fallback)
	case "MaxForce":
		return m.Label("editor.stage.field.MaxForce", fallback)
	case "MaxTorque":
		return m.Label("editor.stage.field.MaxTorque", fallback)
	case "Normal":
		return m.Label("editor.vfx.normal", fallback)
	case "RestLength":
		return m.Label("editor.stage.field.RestLength", fallback)
	case "MaxTensionForce":
		return m.Label("editor.stage.field.MaxTensionForce", fallback)
	case "MaxCompressionForce":
		return m.Label("editor.stage.field.MaxCompressionForce", fallback)
	case "TargetTranslation":
		return m.Label("editor.stage.field.TargetTranslation", fallback)
	case "LowerTranslation":
		return m.Label("editor.stage.field.LowerTranslation", fallback)
	case "UpperTranslation":
		return m.Label("editor.stage.field.UpperTranslation", fallback)
	case "TargetAngleDegrees":
		return m.Label("editor.stage.field.TargetAngleDegrees", fallback)
	case "LowerAngleDegrees":
		return m.Label("editor.stage.field.LowerAngleDegrees", fallback)
	case "UpperAngleDegrees":
		return m.Label("editor.stage.field.UpperAngleDegrees", fallback)
	case "MaxMotorTorque":
		return m.Label("editor.stage.field.MaxMotorTorque", fallback)
	case "MotorSpeedDegrees":
		return m.Label("editor.stage.field.MotorSpeedDegrees", fallback)
	case "TargetRotationDegrees":
		return m.Label("editor.stage.field.TargetRotationDegrees", fallback)
	case "EnableConeLimit":
		return m.Label("editor.stage.field.EnableConeLimit", fallback)
	case "ConeAngleDegrees":
		return m.Label("editor.stage.field.ConeAngleDegrees", fallback)
	case "EnableTwistLimit":
		return m.Label("editor.stage.field.EnableTwistLimit", fallback)
	case "LowerTwistAngleDegrees":
		return m.Label("editor.stage.field.LowerTwistAngleDegrees", fallback)
	case "UpperTwistAngleDegrees":
		return m.Label("editor.stage.field.UpperTwistAngleDegrees", fallback)
	case "MotorVelocityDegrees":
		return m.Label("editor.stage.field.MotorVelocityDegrees", fallback)
	case "HalfWidth":
		return m.Label("editor.stage.field.HalfWidth", fallback)
	case "MaxSuspensionLength":
		return m.Label("editor.stage.field.MaxSuspensionLength", fallback)
	case "SuspensionHertz":
		return m.Label("editor.stage.field.SuspensionHertz", fallback)
	case "SuspensionDampingRatio":
		return m.Label("editor.stage.field.SuspensionDampingRatio", fallback)
	case "BumpDampingRatio":
		return m.Label("editor.stage.field.BumpDampingRatio", fallback)
	case "MaxSuspensionForce":
		return m.Label("editor.stage.field.MaxSuspensionForce", fallback)
	case "BumpStopHertz":
		return m.Label("editor.stage.field.BumpStopHertz", fallback)
	case "BumpStopDampingRatio":
		return m.Label("editor.stage.field.BumpStopDampingRatio", fallback)
	case "LateralFriction":
		return m.Label("editor.stage.field.LateralFriction", fallback)
	case "RollingFriction":
		return m.Label("editor.stage.field.RollingFriction", fallback)
	case "RollingResistance":
		return m.Label("editor.stage.field.RollingResistance", fallback)
	case "BrakeForce":
		return m.Label("editor.stage.field.BrakeForce", fallback)
	case "TireForceHeight":
		return m.Label("editor.stage.field.TireForceHeight", fallback)
	case "EnableSuspensionSpring":
		return m.Label("editor.stage.field.EnableSuspensionSpring", fallback)
	case "EnableSuspensionLimit":
		return m.Label("editor.stage.field.EnableSuspensionLimit", fallback)
	case "LowerSuspensionLimit":
		return m.Label("editor.stage.field.LowerSuspensionLimit", fallback)
	case "UpperSuspensionLimit":
		return m.Label("editor.stage.field.UpperSuspensionLimit", fallback)
	case "EnableSpinMotor":
		return m.Label("editor.stage.field.EnableSpinMotor", fallback)
	case "MaxSpinTorque":
		return m.Label("editor.stage.field.MaxSpinTorque", fallback)
	case "SpinSpeedDegrees":
		return m.Label("editor.stage.field.SpinSpeedDegrees", fallback)
	case "EnableSteering":
		return m.Label("editor.stage.field.EnableSteering", fallback)
	case "SteeringHertz":
		return m.Label("editor.stage.field.SteeringHertz", fallback)
	case "SteeringDampingRatio":
		return m.Label("editor.stage.field.SteeringDampingRatio", fallback)
	case "TargetSteeringAngleDegrees":
		return m.Label("editor.stage.field.TargetSteeringAngleDegrees", fallback)
	case "MaxSteeringTorque":
		return m.Label("editor.stage.field.MaxSteeringTorque", fallback)
	case "EnableSteeringLimit":
		return m.Label("editor.stage.field.EnableSteeringLimit", fallback)
	case "LowerSteeringLimitDegrees":
		return m.Label("editor.stage.field.LowerSteeringLimitDegrees", fallback)
	case "UpperSteeringLimitDegrees":
		return m.Label("editor.stage.field.UpperSteeringLimitDegrees", fallback)
	case "Placement":
		return m.Label("editor.stage.field.Placement", fallback)
	case "Participation":
		return m.Label("editor.stage.field.Participation", fallback)
	}
	return fallback
}

func componentLabel(m *localization.Messages, key, fallback string) string {
	switch key {
	case "AnimationPlayer":
		return m.Label("editor.stage.component.AnimationPlayer", fallback)
	case "AnimationClip":
		return m.Label("editor.stage.component.AnimationClip", fallback)
	case "AnimationTarget":
		return m.Label("editor.stage.component.AnimationTarget", fallback)
	case "PlayMusicEntityData":
		return m.Label("editor.stage.component.PlayMusicEntityData", fallback)
	case "PlaySoundEntityData":
		return m.Label("editor.stage.component.PlaySoundEntityData", fallback)
	case "CameraEntityData":
		return m.Label("editor.stage.component.CameraEntityData", fallback)
	case "StageReference":
		return m.Label("editor.stage.component.StageReference", fallback)
	case "GIContribution":
		return m.Label("editor.stage.component.GIContribution", fallback)
	case "GIVolume":
		return m.Label("editor.stage.component.GIVolume", fallback)
	case "LightEntityData":
		return m.Label("editor.stage.component.LightEntityData", fallback)
	case "MaterialResponse":
		return m.Label("editor.stage.component.MaterialResponse", fallback)
	case "RVTVolume":
		return m.Label("editor.stage.component.RVTVolume", fallback)
	case "SpatialMesh":
		return m.Label("editor.stage.component.SpatialMesh", fallback)
	case "TerrainVT":
		return m.Label("editor.stage.component.TerrainVT", fallback)
	case "MotionEntityData":
		return m.Label("editor.stage.component.MotionEntityData", fallback)
	case "NavigationSettings":
		return m.Label("editor.stage.component.NavigationSettings", fallback)
	case "NavigationProfile":
		return m.Label("editor.stage.component.NavigationProfile", fallback)
	case "NavigationSurface":
		return m.Label("editor.stage.component.NavigationSurface", fallback)
	case "NavigationCut":
		return m.Label("editor.stage.component.NavigationCut", fallback)
	case "NavigationWater":
		return m.Label("editor.stage.component.NavigationWater", fallback)
	case "NavigationSilhouette":
		return m.Label("editor.stage.component.NavigationSilhouette", fallback)
	case "NavigationAgent":
		return m.Label("editor.stage.component.NavigationAgent", fallback)
	case "NavigationLink":
		return m.Label("editor.stage.component.NavigationLink", fallback)
	case "NavigationRoute":
		return m.Label("editor.stage.component.NavigationRoute", fallback)
	case "Box3DBodyEntityData":
		return m.Label("editor.stage.component.Box3DBodyEntityData", fallback)
	case "SkinAnimationEntityData":
		return m.Label("editor.stage.component.SkinAnimationEntityData", fallback)
	case "SpriteEntityData":
		return m.Label("editor.stage.component.SpriteEntityData", fallback)
	case "TimelineEntityData":
		return m.Label("editor.stage.component.TimelineEntityData", fallback)
	case "TweenTransformEntityData":
		return m.Label("editor.stage.component.TweenTransformEntityData", fallback)
	case "Box3DDistanceJoint":
		return m.Label("editor.stage.component.Box3DDistanceJoint", fallback)
	case "Box3DFilterJoint":
		return m.Label("editor.stage.component.Box3DFilterJoint", fallback)
	case "Box3DMotionLockJoint":
		return m.Label("editor.stage.component.Box3DMotionLockJoint", fallback)
	case "Box3DMotorJoint":
		return m.Label("editor.stage.component.Box3DMotorJoint", fallback)
	case "Box3DMoverJoint":
		return m.Label("editor.stage.component.Box3DMoverJoint", fallback)
	case "Box3DParallelJoint":
		return m.Label("editor.stage.component.Box3DParallelJoint", fallback)
	case "Box3DPogoJoint":
		return m.Label("editor.stage.component.Box3DPogoJoint", fallback)
	case "Box3DPrismaticJoint":
		return m.Label("editor.stage.component.Box3DPrismaticJoint", fallback)
	case "Box3DRevoluteJoint":
		return m.Label("editor.stage.component.Box3DRevoluteJoint", fallback)
	case "Box3DSphericalJoint":
		return m.Label("editor.stage.component.Box3DSphericalJoint", fallback)
	case "Box3DTireJoint":
		return m.Label("editor.stage.component.Box3DTireJoint", fallback)
	case "Box3DWeldJoint":
		return m.Label("editor.stage.component.Box3DWeldJoint", fallback)
	case "Box3DWheelJoint":
		return m.Label("editor.stage.component.Box3DWheelJoint", fallback)
	}
	return fallback
}

func optionLabel(m *localization.Messages, key, fallback string) string {
	switch key {
	case "Cube":
		return m.Label("editor.stage.ui.cube", "Cube")
	case "Arrow":
		return m.Label("editor.stage.ui.arrow", "Arrow")
	case "Plane":
		return m.Label("editor.stage.ui.plane", "Plane")
	case "once", "Once":
		return m.Label("editor.stage.option.once", fallback)
	case "loop", "Loop":
		return m.Label("editor.stage.option.loop", fallback)
	case "pingpong":
		return m.Label("editor.stage.option.pingpong", fallback)
	case "fixed":
		return m.Label("editor.stage.option.fixed", fallback)
	case "expand":
		return m.Label("editor.stage.option.expand", fallback)
	case "reference":
		return m.Label("editor.stage.option.reference", fallback)
	case "screen":
		return m.Label("editor.stage.option.screen", fallback)
	case "automatic":
		return m.Label("editor.stage.option.automatic", fallback)
	case "static", "Static":
		return m.Label("editor.stage.option.static", fallback)
	case "dynamic", "Dynamic":
		return m.Label("editor.stage.option.dynamic", fallback)
	case "disabled":
		return m.Label("editor.stage.option.disabled", fallback)
	case "include":
		return m.Label("editor.stage.option.include", fallback)
	case "exclude":
		return m.Label("editor.stage.option.exclude", fallback)
	case "density":
		return m.Label("editor.stage.option.density", fallback)
	case "realtime":
		return m.Label("editor.stage.option.realtime", fallback)
	case "mixed":
		return m.Label("editor.stage.option.mixed", fallback)
	case "baked":
		return m.Label("editor.stage.option.baked", fallback)
	case "always":
		return m.Label("editor.stage.option.always", fallback)
	case "never":
		return m.Label("editor.stage.option.never", fallback)
	case "from-volume":
		return m.Label("editor.stage.option.from_volume", fallback)
	case "inherit":
		return m.Label("editor.stage.option.inherit", fallback)
	case "texture":
		return m.Label("editor.stage.option.texture", fallback)
	case "opaque":
		return m.Label("editor.stage.option.opaque", fallback)
	case "alpha-cutout":
		return m.Label("editor.stage.option.alpha_cutout", fallback)
	case "transparent":
		return m.Label("editor.stage.option.transparent", fallback)
	case "Perspective":
		return m.Label("editor.stage.option.Perspective", fallback)
	case "Orthographic":
		return m.Label("editor.stage.option.Orthographic", fallback)
	case "Turntable":
		return m.Label("editor.stage.option.Turntable", fallback)
	case "Directional":
		return m.Label("editor.stage.option.Directional", fallback)
	case "Point":
		return m.Label("editor.stage.option.Point", fallback)
	case "Spot":
		return m.Label("editor.stage.option.Spot", fallback)
	case "Kinematic":
		return m.Label("editor.stage.option.Kinematic", fallback)
	case "Box":
		return m.Label("editor.stage.option.Box", fallback)
	case "Sphere":
		return m.Label("editor.stage.option.Sphere", fallback)
	case "Capsule":
		return m.Label("editor.stage.option.Capsule", fallback)
	case "Cylinder":
		return m.Label("editor.stage.option.Cylinder", fallback)
	case "Cone":
		return m.Label("editor.stage.option.Cone", fallback)
	case "Mesh":
		return m.Label("editor.stage.option.Mesh", fallback)
	}
	return fallback
}

// Keep the reflected field name and channel order intact for binding and search.
// Only call this for types declared by the engine's shader registry.
func shaderFieldText(m *localization.Messages, field, label, tip string) (string, string) {
	switch field {
	case "Color":
		label = m.Label("editor.vfx.color", label)
		tip = m.Label("editor.stage.shader.help.Color", tip)
	case "VertColors":
		label = m.Label("editor.verts", label)
		tip = m.Label("editor.stage.shader.help.VertColors", tip)
	case "MeRoEmAo":
		label = m.Label("editor.stage.shader.MeRoEmAo", "PBR factors")
		tip = m.Label("editor.stage.shader.help.MeRoEmAo", tip)
	case "UVs":
		tip = m.Label("editor.stage.shader.help.UVs", tip)
	case "ShallowColor":
		label = m.Label("editor.stage.shader.ShallowColor", "Shallows")
		tip = m.Label("editor.stage.shader.help.ShallowColor", tip)
	case "DeepColor":
		label = m.Label("editor.stage.shader.DeepColor", "Deep water")
		tip = m.Label("editor.stage.shader.help.DeepColor", tip)
	case "WaveParams":
		label = m.Label("editor.stage.shader.WaveParams", "Waves")
		tip = m.Label("editor.stage.shader.help.WaveParams", tip)
	case "BrushColor":
		label = m.Label("editor.stage.shader.BrushColor", "Brush color")
		tip = m.Label("editor.stage.shader.help.BrushColor", tip)
	}
	return label, tip
}
