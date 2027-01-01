package vfx_workspace

import (
	"fmt"
	"strconv"

	"kaijuengine.com/localization"
)

// Keep machine errors in English for logs and automation. Translate only
// trusted diagnostic formats at the presentation boundary, including causes.
func (w *Workspace) diagnostic(err error) string {
	if w.Host == nil || w.Host.Messages == nil || err == nil {
		if err == nil {
			return ""
		}
		return err.Error()
	}
	m := w.Host.Messages
	if _, ok := err.(*strconv.NumError); ok {
		return m.Label("editor.vfx.error.inspectorEnterAFiniteNumber", "enter a finite number")
	}
	if err.Error() == conflictMessage {
		return m.Label("editor.vfx.fileChangedExternallyReloadOrSave", conflictMessage)
	}
	d, ok := err.(*localization.Diagnostic)
	if !ok {
		return err.Error()
	}
	switch d.Format {
	case "vfx: choose desktop, handheld or mobile":
		return m.Label("editor.vfx.error.bakeVfxChooseDesktopHandheldOrMobile", "vfx: choose desktop, handheld or mobile")
	case "settings do not support shape %q":
		return m.FormatLabel("editor.vfx.error.cinematicSettingsDoNotSupportShape", "settings do not support shape {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "positive and negative require sixWay lighting":
		return m.Label("editor.vfx.error.cinematicPositiveAndNegativeRequireSixWayLighting", "positive and negative require sixWay lighting")
	case "lighting sixWay requires positive and negative maps on a billboard without a normal map":
		return m.Label("editor.vfx.error.cinematicLightingSixWayRequiresPositiveAndNegativeMapsOnA", "lighting sixWay requires positive and negative maps on a billboard without a normal map")
	case "lighting must be unlit, lit or sixWay":
		return m.Label("editor.vfx.error.cinematicLightingMustBeUnlitLitOrSixWay", "lighting must be unlit, lit or sixWay")
	case "volume requires smoke without a normal map":
		return m.Label("editor.vfx.error.cinematicVolumeRequiresSmokeWithoutANormalMap", "volume requires smoke without a normal map")
	case "density requires volume":
		return m.Label("editor.vfx.error.cinematicDensityRequiresVolume", "density requires volume")
	case "voxels requires volume, a project texture and an atlas side of 2 to 16":
		return m.Label("editor.vfx.error.cinematicVoxelsRequiresVolumeAProjectTextureAndAnAtlas", "voxels requires volume, a project texture and an atlas side of 2 to 16")
	case "frequency requires a pattern":
		return m.Label("editor.vfx.error.cinematicFrequencyRequiresAPattern", "frequency requires a pattern")
	case "pattern cannot be used with volume or distortion":
		return m.Label("editor.vfx.error.cinematicPatternCannotBeUsedWithVolumeOrDistortion", "pattern cannot be used with volume or distortion")
	case "pattern must be rings, veins, cells or rays":
		return m.Label("editor.vfx.error.cinematicPatternMustBeRingsVeinsCellsOrRays", "pattern must be rings, veins, cells or rays")
	case "settings for distortion support only flow, normal and erosion":
		return m.Label("editor.vfx.error.cinematicSettingsForDistortionSupportOnlyFlowNormalAndErosion", "settings for distortion support only flow, normal and erosion")
	case "normal requires lit shading, fresnel or distortion":
		return m.Label("editor.vfx.error.cinematicNormalRequiresLitShadingFresnelOrDistortion", "normal requires lit shading, fresnel or distortion")
	case "scattering and shadow require lighting":
		return m.Label("editor.vfx.error.cinematicScatteringAndShadowRequireLighting", "scattering and shadow require lighting")
	case "edge requires erosion":
		return m.Label("editor.vfx.error.cinematicEdgeRequiresErosion", "edge requires erosion")
	case "%s must be a project texture ID":
		return m.FormatLabel("editor.vfx.error.cinematicMustBeAProjectTextureID", "{field} must be a project texture ID", localization.Args{"field": d.Args[0]})
	case "%s must be in [%g,%g]":
		return m.FormatLabel("editor.vfx.error.cinematicMustBeIn", "{field} must be in [{value},{value3}]", localization.Args{"field": d.Args[0], "value": fmt.Sprintf("%g", d.Args[1]), "value3": fmt.Sprintf("%g", d.Args[2])})
	case "unknown collision.response %q":
		return m.FormatLabel("editor.vfx.error.collisionUnknownCollisionResponse", "unknown collision.response {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "collision.restitution and friction must be in [0,1]":
		return m.Label("editor.vfx.error.collisionCollisionRestitutionAndFrictionMustBeIn01", "collision.restitution and friction must be in [0,1]")
	case "collision dimensions must be finite":
		return m.Label("editor.vfx.error.collisionCollisionDimensionsMustBeFinite", "collision dimensions must be finite")
	case "collision.normal requires a plane":
		return m.Label("editor.vfx.error.collisionCollisionNormalRequiresAPlane", "collision.normal requires a plane")
	case "collision.halfExtents requires a box":
		return m.Label("editor.vfx.error.collisionCollisionHalfExtentsRequiresABox", "collision.halfExtents requires a box")
	case "collision.radius requires a sphere":
		return m.Label("editor.vfx.error.collisionCollisionRadiusRequiresASphere", "collision.radius requires a sphere")
	case "collision.normal cannot be normalized":
		return m.Label("editor.vfx.error.collisionCollisionNormalCannotBeNormalized", "collision.normal cannot be normalized")
	case "collision.radius must be positive with finite nonzero square":
		return m.Label("editor.vfx.error.collisionCollisionRadiusMustBePositiveWithFiniteNonzeroSquare", "collision.radius must be positive with finite nonzero square")
	case "collision.halfExtents must be positive on every axis":
		return m.Label("editor.vfx.error.collisionCollisionHalfExtentsMustBePositiveOnEveryAxis", "collision.halfExtents must be positive on every axis")
	case "collision.center requires a plane, sphere or box":
		return m.Label("editor.vfx.error.collisionCollisionCenterRequiresAPlaneSphereOrBox", "collision.center requires a plane, sphere or box")
	case "unknown collision.shape %q":
		return m.FormatLabel("editor.vfx.error.collisionUnknownCollisionShape", "unknown collision.shape {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "curve key requires time":
		return m.Label("editor.vfx.error.curveCurveKeyRequiresTime", "curve key requires time")
	case "appearance.%sKeys needs one entry per %s value (%d)":
		return m.FormatLabel("editor.vfx.error.curveAppearanceKeysNeedsOneEntryPerValue", "appearance.{field}Keys needs one entry per {field2} value ({number})", localization.Args{"field": d.Args[0], "field2": d.Args[1], "number": d.Args[2]})
	case "appearance.%sKeys[%d].time must increase strictly in [0,1]":
		return m.FormatLabel("editor.vfx.error.curveAppearanceKeysTimeMustIncreaseStrictlyIn01", "appearance.{field}Keys[{number}].time must increase strictly in [0,1]", localization.Args{"field": d.Args[0], "number": d.Args[1]})
	case "appearance.%sKeys[%d].handles requires bezier easing":
		return m.FormatLabel("editor.vfx.error.curveAppearanceKeysHandlesRequiresBezierEasing", "appearance.{field}Keys[{number}].handles requires bezier easing", localization.Args{"field": d.Args[0], "number": d.Args[1]})
	case "appearance.%sKeys[%d] has no following segment to ease":
		return m.FormatLabel("editor.vfx.error.curveAppearanceKeysHasNoFollowingSegmentToEase", "appearance.{field}Keys[{number}] has no following segment to ease", localization.Args{"field": d.Args[0], "number": d.Args[1]})
	case "appearance.%sKeys[%d].handles must be in [0,1]":
		return m.FormatLabel("editor.vfx.error.curveAppearanceKeysHandlesMustBeIn01", "appearance.{field}Keys[{number}].handles must be in [0,1]", localization.Args{"field": d.Args[0], "number": d.Args[1]})
	case "appearance.%sKeys[%d] has unknown ease %q":
		return m.FormatLabel("editor.vfx.error.curveAppearanceKeysHasUnknownEase", "appearance.{field}Keys[{number}] has unknown ease {name}", localization.Args{"field": d.Args[0], "number": d.Args[1], "name": fmt.Sprintf("%q", d.Args[2])})
	case "appearance.sizeRange requires ordered multipliers in [0,1]":
		return m.Label("editor.vfx.error.curveAppearanceSizeRangeRequiresOrderedMultipliersIn01", "appearance.sizeRange requires ordered multipliers in [0,1]")
	case "appearance.opacityRange requires ordered multipliers in [0,1]":
		return m.Label("editor.vfx.error.curveAppearanceOpacityRangeRequiresOrderedMultipliersIn01", "appearance.opacityRange requires ordered multipliers in [0,1]")
	case "unknown appearance.blend %q":
		return m.FormatLabel("editor.vfx.error.effectUnknownAppearanceBlend", "unknown appearance.blend {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "light layers cannot sample textures or depth":
		return m.Label("editor.vfx.error.effectLightLayersCannotSampleTexturesOrDepth", "light layers cannot sample textures or depth")
	case "appearance.shape sprite requires a texture":
		return m.Label("editor.vfx.error.effectAppearanceShapeSpriteRequiresATexture", "appearance.shape sprite requires a texture")
	case "unknown appearance.shape %q":
		return m.FormatLabel("editor.vfx.error.effectUnknownAppearanceShape", "unknown appearance.shape {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "appearance.softDistance must be zero or in [0.0001,1000]":
		return m.Label("editor.vfx.error.effectAppearanceSoftDistanceMustBeZeroOrIn00001", "appearance.softDistance must be zero or in [0.0001,1000]")
	case "appearance.flipbook requires a texture and 1..32 columns and rows":
		return m.Label("editor.vfx.error.effectAppearanceFlipbookRequiresATextureAnd132Columns", "appearance.flipbook requires a texture and 1..32 columns and rows")
	case "vfx: unsupported version %d (expected %d)":
		return m.FormatLabel("editor.vfx.error.effectVfxUnsupportedVersionExpected", "vfx: unsupported version {number} (expected {number2})", localization.Args{"number": d.Args[0], "number2": d.Args[1]})
	case "vfx: name must not be blank":
		return m.Label("editor.vfx.error.effectVfxNameMustNotBeBlank", "vfx: name must not be blank")
	case "vfx: wind must be finite":
		return m.Label("editor.vfx.error.effectVfxWindMustBeFinite", "vfx: wind must be finite")
	case "vfx: expected 1..%d layers":
		return m.FormatLabel("editor.vfx.error.effectVfxExpected1Layers", "vfx: expected 1..{number} layers", localization.Args{"number": d.Args[0]})
	case "vfx: %w":
		return m.FormatLabel("editor.vfx.error.effectVfx", "vfx: {reason}", localization.Args{"reason": w.diagnostic(d.Unwrap())})
	case "vfx: layers[%d].name %q must be nonblank and unique":
		return m.FormatLabel("editor.vfx.error.effectVfxLayersNameMustBeNonblankAndUnique", "vfx: layers[{index}].name {name} must be nonblank and unique", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1])})
	case "vfx: layers[%d] %q: capacity exceeds remaining budget of %d (effect limit %d)":
		return m.FormatLabel("editor.vfx.error.effectVfxLayersCapacityExceedsRemainingBudgetOfEffectLimit", "vfx: layers[{index}] {name}: capacity exceeds remaining budget of {number} (effect limit {number4})", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1]), "number": d.Args[2], "number4": d.Args[3]})
	case "vfx: layers[%d] %q: %w":
		return m.FormatLabel("editor.vfx.error.effectVfxLayers", "vfx: layers[{index}] {name}: {reason}", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1]), "reason": w.diagnostic(d.Unwrap())})
	case "vfx: layers[%d] %q: render capacity including strip segments exceeds %d":
		return m.FormatLabel("editor.vfx.error.effectVfxLayersRenderCapacityIncludingStripSegmentsExceeds", "vfx: layers[{index}] {name}: render capacity including strip segments exceeds {number}", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1]), "number": d.Args[2]})
	case "group needs nonempty folder names separated by /":
		return m.Label("editor.vfx.error.effectGroupNeedsNonemptyFolderNamesSeparatedBy", "group needs nonempty folder names separated by /")
	case "capacity must be in [1,%d]":
		return m.FormatLabel("editor.vfx.error.effectCapacityMustBeIn1", "capacity must be in [1,{number}]", localization.Args{"number": d.Args[0]})
	case "qualityPriority must be background, normal, high or critical":
		return m.Label("editor.vfx.error.effectQualityPriorityMustBeBackgroundNormalHighOrCritical", "qualityPriority must be background, normal, high or critical")
	case "lifetime must be an ordered pair in (0,3600]":
		return m.Label("editor.vfx.error.effectLifetimeMustBeAnOrderedPairIn03600", "lifetime must be an ordered pair in (0,3600]")
	case "velocity must be finite":
		return m.Label("editor.vfx.error.effectVelocityMustBeFinite", "velocity must be finite")
	case "spread must be finite and nonnegative":
		return m.Label("editor.vfx.error.effectSpreadMustBeFiniteAndNonnegative", "spread must be finite and nonnegative")
	case "offset must be finite":
		return m.Label("editor.vfx.error.effectOffsetMustBeFinite", "offset must be finite")
	case "acceleration must be finite":
		return m.Label("editor.vfx.error.effectAccelerationMustBeFinite", "acceleration must be finite")
	case "windResponse must be finite":
		return m.Label("editor.vfx.error.effectWindResponseMustBeFinite", "windResponse must be finite")
	case "radius must be finite and nonnegative":
		return m.Label("editor.vfx.error.effectRadiusMustBeFiniteAndNonnegative", "radius must be finite and nonnegative")
	case "appearance.mesh must be a project mesh ID or primitive on a mesh layer":
		return m.Label("editor.vfx.error.effectAppearanceMeshMustBeAProjectMeshIDOr", "appearance.mesh must be a project mesh ID or primitive on a mesh layer")
	case "a light layer reserves one point light, set capacity to 1":
		return m.Label("editor.vfx.error.effectALightLayerReservesOnePointLightSetCapacity", "a light layer reserves one point light, set capacity to 1")
	case "appearance.cinematic.%w":
		return m.FormatLabel("editor.vfx.error.effectAppearanceCinematic", "appearance.cinematic.{reason}", localization.Args{"reason": w.diagnostic(d.Unwrap())})
	case "appearance.texture %q requires a %dx%d flipbook":
		return m.FormatLabel("editor.vfx.error.effectAppearanceTextureRequiresAXFlipbook", "appearance.texture {name} requires a {number}x{number3} flipbook", localization.Args{"name": fmt.Sprintf("%q", d.Args[0]), "number": d.Args[1], "number3": d.Args[2]})
	case "appearance.texture must be a project content ID or a known built-in texture, got %q":
		return m.FormatLabel("editor.vfx.error.effectAppearanceTextureMustBeAProjectContentIDOr", "appearance.texture must be a project content ID or a known built-in texture, got {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "appearance.aspect must be finite and nonnegative":
		return m.Label("editor.vfx.error.effectAppearanceAspectMustBeFiniteAndNonnegative", "appearance.aspect must be finite and nonnegative")
	case "appearance.emission must be finite and nonnegative":
		return m.Label("editor.vfx.error.effectAppearanceEmissionMustBeFiniteAndNonnegative", "appearance.emission must be finite and nonnegative")
	case "appearance.size needs 1..%d keys":
		return m.FormatLabel("editor.vfx.error.effectAppearanceSizeNeeds1Keys", "appearance.size needs 1..{number} keys", localization.Args{"number": d.Args[0]})
	case "appearance.color needs 1..%d keys":
		return m.FormatLabel("editor.vfx.error.effectAppearanceColorNeeds1Keys", "appearance.color needs 1..{number} keys", localization.Args{"number": d.Args[0]})
	case "appearance.opacity exceeds %d keys":
		return m.FormatLabel("editor.vfx.error.effectAppearanceOpacityExceedsKeys", "appearance.opacity exceeds {number} keys", localization.Args{"number": d.Args[0]})
	case "appearance.size[%d] must be finite and nonnegative":
		return m.FormatLabel("editor.vfx.error.effectAppearanceSizeMustBeFiniteAndNonnegative", "appearance.size[{index}] must be finite and nonnegative", localization.Args{"index": d.Args[0]})
	case "appearance.size[%d] times appearance.aspect must be finite":
		return m.FormatLabel("editor.vfx.error.effectAppearanceSizeTimesAppearanceAspectMustBeFinite", "appearance.size[{index}] times appearance.aspect must be finite", localization.Args{"index": d.Args[0]})
	case "appearance.opacity[%d] must be in [0,1]":
		return m.FormatLabel("editor.vfx.error.effectAppearanceOpacityMustBeIn01", "appearance.opacity[{index}] must be in [0,1]", localization.Args{"index": d.Args[0]})
	case "expected #RRGGBB at appearance.color[%d]":
		return m.FormatLabel("editor.vfx.error.effectExpectedRRGGBBAtAppearanceColor", "expected #RRGGBB at appearance.color[{index}]", localization.Args{"index": d.Args[0]})
	case "invalid appearance.color[%d]: %w":
		return m.FormatLabel("editor.vfx.error.effectInvalidAppearanceColor", "invalid appearance.color[{index}]: {reason}", localization.Args{"index": d.Args[0], "reason": w.diagnostic(d.Unwrap())})
	case "markers exceeds %d entries":
		return m.FormatLabel("editor.vfx.error.emissionMarkersExceedsEntries", "markers exceeds {number} entries", localization.Args{"number": d.Args[0]})
	case "markers[%q] needs a nonblank name":
		return m.FormatLabel("editor.vfx.error.emissionMarkersNeedsANonblankName", "markers[{name}] needs a nonblank name", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "markers[%q] must be in [0,3600]":
		return m.FormatLabel("editor.vfx.error.emissionMarkersMustBeIn03600", "markers[{name}] must be in [0,3600]", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "%s must be in [0,3600]":
		return m.FormatLabel("editor.vfx.error.emissionMustBeIn03600", "{field} must be in [0,3600]", localization.Args{"field": d.Args[0]})
	case "at references unknown marker %q":
		return m.FormatLabel("editor.vfx.error.emissionAtReferencesUnknownMarker", "at references unknown marker {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "%s plus marker %q exceeds 3600 seconds":
		return m.FormatLabel("editor.vfx.error.emissionPlusMarkerExceeds3600Seconds", "{field} plus marker {name} exceeds 3600 seconds", localization.Args{"field": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1])})
	case "rate must be in [0,%d] and zero requires emission.bursts, ratePerUnit or events":
		return m.FormatLabel("editor.vfx.error.emissionRateMustBeIn0AndZeroRequiresEmission", "rate must be in [0,{number}] and zero requires emission.bursts, ratePerUnit or events", localization.Args{"number": d.Args[0]})
	case "emission.%w":
		return m.FormatLabel("editor.vfx.error.emissionEmission", "emission.{reason}", localization.Args{"reason": w.diagnostic(d.Unwrap())})
	case "emission.duration must be in [0,3600]":
		return m.Label("editor.vfx.error.emissionEmissionDurationMustBeIn03600", "emission.duration must be in [0,3600]")
	case "emission.loop requires a positive duration":
		return m.Label("editor.vfx.error.emissionEmissionLoopRequiresAPositiveDuration", "emission.loop requires a positive duration")
	case "emission.path requires the path shape":
		return m.Label("editor.vfx.error.emissionEmissionPathRequiresThePathShape", "emission.path requires the path shape")
	case "emission.triangles requires the surface shape":
		return m.Label("editor.vfx.error.emissionEmissionTrianglesRequiresTheSurfaceShape", "emission.triangles requires the surface shape")
	case "emission.normalSpeed requires a finite speed and the surface or box shape":
		return m.Label("editor.vfx.error.emissionEmissionNormalSpeedRequiresAFiniteSpeedAndTheSurface", "emission.normalSpeed requires a finite speed and the surface or box shape")
	case "box emission requires a positive radius (half extent)":
		return m.Label("editor.vfx.error.emissionBoxEmissionRequiresAPositiveRadiusHalfExtent", "box emission requires a positive radius (half extent)")
	case "emission.triangles: %w":
		return m.FormatLabel("editor.vfx.error.emissionEmissionTriangles", "emission.triangles: {reason}", localization.Args{"reason": w.diagnostic(d.Unwrap())})
	case "emission.path requires 2..%d points":
		return m.FormatLabel("editor.vfx.error.emissionEmissionPathRequires2Points", "emission.path requires 2..{number} points", localization.Args{"number": d.Args[0]})
	case "emission.path segment %d needs a finite positive length":
		return m.FormatLabel("editor.vfx.error.emissionEmissionPathSegmentNeedsAFinitePositiveLength", "emission.path segment {number} needs a finite positive length", localization.Args{"number": d.Args[0]})
	case "unknown emission.shape %q":
		return m.FormatLabel("editor.vfx.error.emissionUnknownEmissionShape", "unknown emission.shape {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "emission.bursts exceeds %d entries":
		return m.FormatLabel("editor.vfx.error.emissionEmissionBurstsExceedsEntries", "emission.bursts exceeds {number} entries", localization.Args{"number": d.Args[0]})
	case "emission.bursts[%d].%w":
		return m.FormatLabel("editor.vfx.error.emissionEmissionBursts", "emission.bursts[{index}].{reason}", localization.Args{"index": d.Args[0], "reason": w.diagnostic(d.Unwrap())})
	case "emission.bursts[%d].count must be in [1,%d]":
		return m.FormatLabel("editor.vfx.error.emissionEmissionBurstsCountMustBeIn1", "emission.bursts[{index}].count must be in [1,{number}]", localization.Args{"index": d.Args[0], "number": d.Args[1]})
	case "emission.bursts[%d] must fall before emission.duration at %d Hz":
		return m.FormatLabel("editor.vfx.error.emissionEmissionBurstsMustFallBeforeEmissionDurationAtHz", "emission.bursts[{index}] must fall before emission.duration at {number} Hz", localization.Args{"index": d.Args[0], "number": d.Args[1]})
	case "emission.bursts exceed %d particles on tick %d":
		return m.FormatLabel("editor.vfx.error.emissionEmissionBurstsExceedParticlesOnTick", "emission.bursts exceed {number} particles on tick {number2}", localization.Args{"number": d.Args[0], "number2": d.Args[1]})
	case "collision requires world-space particles without strips":
		return m.Label("editor.vfx.error.eventsCollisionRequiresWorldSpaceParticlesWithoutStrips", "collision requires world-space particles without strips")
	case "eventBudget requires events and must be in [0,capacity]":
		return m.Label("editor.vfx.error.eventsEventBudgetRequiresEventsAndMustBeIn0Capacity", "eventBudget requires events and must be in [0,capacity]")
	case "at most %d events per layer":
		return m.FormatLabel("editor.vfx.error.eventsAtMostEventsPerLayer", "at most {number} events per layer", localization.Args{"number": d.Args[0]})
	case "event receivers require world space, source attachment and no emitter inheritance or ratePerUnit":
		return m.Label("editor.vfx.error.eventsEventReceiversRequireWorldSpaceSourceAttachmentAndNo", "event receivers require world space, source attachment and no emitter inheritance or ratePerUnit")
	case "events[%d].count must be in [1,%d]":
		return m.FormatLabel("editor.vfx.error.eventsEventsCountMustBeIn1", "events[{index}].count must be in [1,{number}]", localization.Args{"index": d.Args[0], "number": d.Args[1]})
	case "events[%d].inheritVelocity must be in [0,1]":
		return m.FormatLabel("editor.vfx.error.eventsEventsInheritVelocityMustBeIn01", "events[{index}].inheritVelocity must be in [0,1]", localization.Args{"index": d.Args[0]})
	case "events[%d] trigger requires a name and no source or inherited velocity":
		return m.FormatLabel("editor.vfx.error.eventsEventsTriggerRequiresANameAndNoSourceOr", "events[{index}] trigger requires a name and no source or inherited velocity", localization.Args{"index": d.Args[0]})
	case "events[%d] requires a source layer and no trigger name":
		return m.FormatLabel("editor.vfx.error.eventsEventsRequiresASourceLayerAndNoTriggerName", "events[{index}] requires a source layer and no trigger name", localization.Args{"index": d.Args[0]})
	case "events[%d].threshold requires threshold or distance":
		return m.FormatLabel("editor.vfx.error.eventsEventsThresholdRequiresThresholdOrDistance", "events[{index}].threshold requires threshold or distance", localization.Args{"index": d.Args[0]})
	case "events[%d].threshold must be strictly between 0 and 1":
		return m.FormatLabel("editor.vfx.error.eventsEventsThresholdMustBeStrictlyBetween0And1", "events[{index}].threshold must be strictly between 0 and 1", localization.Args{"index": d.Args[0]})
	case "events[%d].threshold must be positive distance":
		return m.FormatLabel("editor.vfx.error.eventsEventsThresholdMustBePositiveDistance", "events[{index}].threshold must be positive distance", localization.Args{"index": d.Args[0]})
	case "events[%d] unknown event %q":
		return m.FormatLabel("editor.vfx.error.eventsEventsUnknownEvent", "events[{index}] unknown event {name}", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1])})
	case "vfx: %q events[%d] missing source layer %q":
		return m.FormatLabel("editor.vfx.error.eventsVfxEventsMissingSourceLayer", "vfx: {name} events[{number}] missing source layer {name3}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0]), "number": d.Args[1], "name3": fmt.Sprintf("%q", d.Args[2])})
	case "vfx: %q events[%d] needs a world-space source without strips":
		return m.FormatLabel("editor.vfx.error.eventsVfxEventsNeedsAWorldSpaceSourceWithoutStrips", "vfx: {name} events[{number}] needs a world-space source without strips", localization.Args{"name": fmt.Sprintf("%q", d.Args[0]), "number": d.Args[1]})
	case "vfx: %q events[%d] needs collision on %q":
		return m.FormatLabel("editor.vfx.error.eventsVfxEventsNeedsCollisionOn", "vfx: {name} events[{number}] needs collision on {name3}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0]), "number": d.Args[1], "name3": fmt.Sprintf("%q", d.Args[2])})
	case "unknown VFX preset %q":
		return m.FormatLabel("editor.vfx.error.libraryUnknownVFXPreset", "unknown VFX preset {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "motion exceeds %d operations":
		return m.FormatLabel("editor.vfx.error.motionMotionExceedsOperations", "motion exceeds {number} operations", localization.Args{"number": d.Args[0]})
	case "motion[%d] needs finite strength":
		return m.FormatLabel("editor.vfx.error.motionMotionNeedsFiniteStrength", "motion[{index}] needs finite strength", localization.Args{"index": d.Args[0]})
	case "motion[%d] %s needs nonnegative strength":
		return m.FormatLabel("editor.vfx.error.motionMotionNeedsNonnegativeStrength", "motion[{index}] {field} needs nonnegative strength", localization.Args{"index": d.Args[0], "field": d.Args[1]})
	case "motion[%d] speed and seed require turbulence or curl":
		return m.FormatLabel("editor.vfx.error.motionMotionSpeedAndSeedRequireTurbulenceOrCurl", "motion[{index}] speed and seed require turbulence or curl", localization.Args{"index": d.Args[0]})
	case "motion[%d] frequency requires turbulence, curl or oscillate":
		return m.FormatLabel("editor.vfx.error.motionMotionFrequencyRequiresTurbulenceCurlOrOscillate", "motion[{index}] frequency requires turbulence, curl or oscillate", localization.Args{"index": d.Args[0]})
	case "motion[%d] axis requires vortex or oscillate":
		return m.FormatLabel("editor.vfx.error.motionMotionAxisRequiresVortexOrOscillate", "motion[{index}] axis requires vortex or oscillate", localization.Args{"index": d.Args[0]})
	case "motion[%d] center requires attract, repel or field":
		return m.FormatLabel("editor.vfx.error.motionMotionCenterRequiresAttractRepelOrField", "motion[{index}] center requires attract, repel or field", localization.Args{"index": d.Args[0]})
	case "motion[%d] radius requires attract, repel, field or flock":
		return m.FormatLabel("editor.vfx.error.motionMotionRadiusRequiresAttractRepelFieldOrFlock", "motion[{index}] radius requires attract, repel, field or flock", localization.Args{"index": d.Args[0]})
	case "motion[%d] center and radius must be finite with nonnegative radius":
		return m.FormatLabel("editor.vfx.error.motionMotionCenterAndRadiusMustBeFiniteWithNonnegative", "motion[{index}] center and radius must be finite with nonnegative radius", localization.Args{"index": d.Args[0]})
	case "motion[%d] points require field, morph or spline":
		return m.FormatLabel("editor.vfx.error.motionMotionPointsRequireFieldMorphOrSpline", "motion[{index}] points require field, morph or spline", localization.Args{"index": d.Args[0]})
	case "motion[%d] points exceeds %d entries":
		return m.FormatLabel("editor.vfx.error.motionMotionPointsExceedsEntries", "motion[{index}] points exceeds {number} entries", localization.Args{"index": d.Args[0], "number": d.Args[1]})
	case "motion[%d] points[%d] must be finite":
		return m.FormatLabel("editor.vfx.error.motionMotionPointsMustBeFinite", "motion[{index}] points[{number}] must be finite", localization.Args{"index": d.Args[0], "number": d.Args[1]})
	case "motion[%d] %s needs positive frequency and finite speed":
		return m.FormatLabel("editor.vfx.error.motionMotionNeedsPositiveFrequencyAndFiniteSpeed", "motion[{index}] {field} needs positive frequency and finite speed", localization.Args{"index": d.Args[0], "field": d.Args[1]})
	case "motion[%d] oscillate needs a nonzero axis and frequency in (0,30] Hz":
		return m.FormatLabel("editor.vfx.error.motionMotionOscillateNeedsANonzeroAxisAndFrequencyIn", "motion[{index}] oscillate needs a nonzero axis and frequency in (0,30] Hz", localization.Args{"index": d.Args[0]})
	case "motion[%d] spline needs 2..%d points and strength in [0,1]":
		return m.FormatLabel("editor.vfx.error.motionMotionSplineNeeds2PointsAndStrengthIn0", "motion[{index}] spline needs 2..{number} points and strength in [0,1]", localization.Args{"index": d.Args[0], "number": d.Args[1]})
	case "motion[%d] morph needs at least one point and strength in [0,1]":
		return m.FormatLabel("editor.vfx.error.motionMotionMorphNeedsAtLeastOnePointAndStrength", "motion[{index}] morph needs at least one point and strength in [0,1]", localization.Args{"index": d.Args[0]})
	case "motion[%d] field needs a cubic grid of 2..16 points per side and positive radius":
		return m.FormatLabel("editor.vfx.error.motionMotionFieldNeedsACubicGridOf216", "motion[{index}] field needs a cubic grid of 2..16 points per side and positive radius", localization.Args{"index": d.Args[0]})
	case "motion[%d] flock needs positive radius":
		return m.FormatLabel("editor.vfx.error.motionMotionFlockNeedsPositiveRadius", "motion[{index}] flock needs positive radius", localization.Args{"index": d.Args[0]})
	case "motion[%d] vortex needs a nonzero axis and a nonzero angular speed of at most half a turn per tick":
		return m.FormatLabel("editor.vfx.error.motionMotionVortexNeedsANonzeroAxisAndANonzero", "motion[{index}] vortex needs a nonzero axis and a nonzero angular speed of at most half a turn per tick", localization.Args{"index": d.Args[0]})
	case "motion[%d] unknown type %q":
		return m.FormatLabel("editor.vfx.error.motionMotionUnknownType", "motion[{index}] unknown type {name}", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1])})
	case "vfx: missing plan":
		return m.Label("editor.vfx.error.parametervaluesVfxMissingPlan", "vfx: missing plan")
	case "vfx: unknown parameter %q":
		return m.FormatLabel("editor.vfx.error.parametervaluesVfxUnknownParameter", "vfx: unknown parameter {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "vfx: parameter %q expects a number in [%g,%g]":
		return m.FormatLabel("editor.vfx.error.parametervaluesVfxParameterExpectsANumberIn", "vfx: parameter {name} expects a number in [{value},{value3}]", localization.Args{"name": fmt.Sprintf("%q", d.Args[0]), "value": fmt.Sprintf("%g", d.Args[1]), "value3": fmt.Sprintf("%g", d.Args[2])})
	case "vfx: parameter %q expects four RGBA values in [0,1]":
		return m.FormatLabel("editor.vfx.error.parametervaluesVfxParameterExpectsFourRGBAValuesIn01", "vfx: parameter {name} expects four RGBA values in [0,1]", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "vfx: parameter %q expects a finite XYZ vector":
		return m.FormatLabel("editor.vfx.error.parametervaluesVfxParameterExpectsAFiniteXYZVector", "vfx: parameter {name} expects a finite XYZ vector", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "vfx: parameter %q overflows at maximum speed":
		return m.FormatLabel("editor.vfx.error.parametervaluesVfxParameterOverflowsAtMaximumSpeed", "vfx: parameter {name} overflows at maximum speed", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "vfx: playback rejected parameter %q":
		return m.FormatLabel("editor.vfx.error.parametervaluesVfxPlaybackRejectedParameter", "vfx: playback rejected parameter {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "parameters exceeds %d entries":
		return m.FormatLabel("editor.vfx.error.parametersParametersExceedsEntries", "parameters exceeds {number} entries", localization.Args{"number": d.Args[0]})
	case "parameters[%d] name %q must be unique, nonempty and trimmed":
		return m.FormatLabel("editor.vfx.error.parametersParametersNameMustBeUniqueNonemptyAndTrimmed", "parameters[{index}] name {name} must be unique, nonempty and trimmed", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1])})
	case "parameter %q has fields incompatible with type %q":
		return m.FormatLabel("editor.vfx.error.parametersParameterHasFieldsIncompatibleWithType", "parameter {name} has fields incompatible with type {name2}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0]), "name2": fmt.Sprintf("%q", d.Args[1])})
	case "parameter %q requires 0 <= min < max and default in [min,max]":
		return m.FormatLabel("editor.vfx.error.parametersParameterRequires0MinMaxAndDefaultInMin", "parameter {name} requires 0 <= min < max and default in [min,max]", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "parameter %q requires a finite vector":
		return m.FormatLabel("editor.vfx.error.parametersParameterRequiresAFiniteVector", "parameter {name} requires a finite vector", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "parameter %q requires RGBA in [0,1]":
		return m.FormatLabel("editor.vfx.error.parametersParameterRequiresRGBAIn01", "parameter {name} requires RGBA in [0,1]", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "parameter %q needs type float, color or vector":
		return m.FormatLabel("editor.vfx.error.parametersParameterNeedsTypeFloatColorOrVector", "parameter {name} needs type float, color or vector", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "bindings exceeds %d entries":
		return m.FormatLabel("editor.vfx.error.parametersBindingsExceedsEntries", "bindings exceeds {number} entries", localization.Args{"number": d.Args[0]})
	case "bindings[%d] unknown parameter %q":
		return m.FormatLabel("editor.vfx.error.parametersBindingsUnknownParameter", "bindings[{index}] unknown parameter {name}", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1])})
	case "bindings[%d] unknown target %q":
		return m.FormatLabel("editor.vfx.error.parametersBindingsUnknownTarget", "bindings[{index}] unknown target {name}", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1])})
	case "bindings[%d] duplicate target %q":
		return m.FormatLabel("editor.vfx.error.parametersBindingsDuplicateTarget", "bindings[{index}] duplicate target {name}", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1])})
	case "bindings[%d] target %q requires a %s parameter":
		return m.FormatLabel("editor.vfx.error.parametersBindingsTargetRequiresAParameter", "bindings[{index}] target {name} requires a {field} parameter", localization.Args{"index": d.Args[0], "name": fmt.Sprintf("%q", d.Args[1]), "field": d.Args[2]})
	case "bindings[%d] rate requires positive rate and rate times max <= %d":
		return m.FormatLabel("editor.vfx.error.parametersBindingsRateRequiresPositiveRateAndRateTimesMax", "bindings[{index}] rate requires positive rate and rate times max <= {number}", localization.Args{"index": d.Args[0], "number": d.Args[1]})
	case "bindings[%d] %s overflows at max":
		return m.FormatLabel("editor.vfx.error.parametersBindingsOverflowsAtMax", "bindings[{index}] {field} overflows at max", localization.Args{"index": d.Args[0], "field": d.Args[1]})
	case "bindings[%d] target requires a beam without an aim anchor":
		return m.FormatLabel("editor.vfx.error.parametersBindingsTargetRequiresABeamWithoutAnAimAnchor", "bindings[{index}] target requires a beam without an aim anchor", localization.Args{"index": d.Args[0]})
	case "bindings[%d] %s exceeds motion limit at max":
		return m.FormatLabel("editor.vfx.error.parametersBindingsExceedsMotionLimitAtMax", "bindings[{index}] {field} exceeds motion limit at max", localization.Args{"index": d.Args[0], "field": d.Args[1]})
	case "bindings: speed overflows at max":
		return m.Label("editor.vfx.error.parametersBindingsSpeedOverflowsAtMax", "bindings: speed overflows at max")
	case "field side must be in [2,16]":
		return m.Label("editor.vfx.error.proceduralFieldSideMustBeIn216", "field side must be in [2,16]")
	case "null is not a VFX value":
		return m.Label("editor.vfx.error.sourceNullIsNotAVFXValue", "null is not a VFX value")
	case "flipbook needs positive columns and rows":
		return m.Label("editor.vfx.error.sourceFlipbookNeedsPositiveColumnsAndRows", "flipbook needs positive columns and rows")
	case "vfx: at most %d recipes and %d layers":
		return m.FormatLabel("editor.vfx.error.sourceVfxAtMostRecipesAndLayers", "vfx: at most {number} recipes and {number2} layers", localization.Args{"number": d.Args[0], "number2": d.Args[1]})
	case "vfx: invalid or reserved recipe name %q":
		return m.FormatLabel("editor.vfx.error.sourceVfxInvalidOrReservedRecipeName", "vfx: invalid or reserved recipe name {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "vfx: recipes[%q]: name belongs on the layer":
		return m.FormatLabel("editor.vfx.error.sourceVfxRecipesNameBelongsOnTheLayer", "vfx: recipes[{name}]: name belongs on the layer", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "vfx: recipes[%q]: %w":
		return m.FormatLabel("editor.vfx.error.sourceVfxRecipes", "vfx: recipes[{name}]: {reason}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0]), "reason": w.diagnostic(d.Unwrap())})
	case "vfx: layers[%d]: %w":
		return m.FormatLabel("editor.vfx.error.sourceVfxLayers", "vfx: layers[{index}]: {reason}", localization.Args{"index": d.Args[0], "reason": w.diagnostic(d.Unwrap())})
	case "unknown recipe %q":
		return m.FormatLabel("editor.vfx.error.sourceUnknownRecipe", "unknown recipe {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "space must be world or local":
		return m.Label("editor.vfx.error.spatialSpaceMustBeWorldOrLocal", "space must be world or local")
	case "inheritVelocity must be in [0,1]":
		return m.Label("editor.vfx.error.spatialInheritVelocityMustBeIn01", "inheritVelocity must be in [0,1]")
	case "ratePerUnit must be in [0,%d]":
		return m.FormatLabel("editor.vfx.error.spatialRatePerUnitMustBeIn0", "ratePerUnit must be in [0,{number}]", localization.Args{"number": d.Args[0]})
	case "aim requires a beam and a nonblank anchor name":
		return m.Label("editor.vfx.error.spatialAimRequiresABeamAndANonblankAnchorName", "aim requires a beam and a nonblank anchor name")
	case "invalid attach %q, expected source, target, anchor:name, layer:name, particle:name or end:name":
		return m.FormatLabel("editor.vfx.error.spatialInvalidAttachExpectedSourceTargetAnchorNameLayerName", "invalid attach {name}, expected source, target, anchor:name, layer:name, particle:name or end:name", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "vfx: layer %q references missing layer %q":
		return m.FormatLabel("editor.vfx.error.spatialVfxLayerReferencesMissingLayer", "vfx: layer {name} references missing layer {name2}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0]), "name2": fmt.Sprintf("%q", d.Args[1])})
	case "vfx: %q is not a beam":
		return m.FormatLabel("editor.vfx.error.spatialVfxIsNotABeam", "vfx: {name} is not a beam", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "vfx: particle attachment %q requires capacity 1":
		return m.FormatLabel("editor.vfx.error.spatialVfxParticleAttachmentRequiresCapacity1", "vfx: particle attachment {name} requires capacity 1", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "vfx: event or attachment cycle at %q":
		return m.FormatLabel("editor.vfx.error.spatialVfxEventOrAttachmentCycleAt", "vfx: event or attachment cycle at {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "appearance.target, coil and turns require a beam":
		return m.Label("editor.vfx.error.stripAppearanceTargetCoilAndTurnsRequireABeam", "appearance.target, coil and turns require a beam")
	case "appearance.segments requires a beam or ribbon":
		return m.Label("editor.vfx.error.stripAppearanceSegmentsRequiresABeamOrRibbon", "appearance.segments requires a beam or ribbon")
	case "appearance.segments must be in [0,256]":
		return m.Label("editor.vfx.error.stripAppearanceSegmentsMustBeIn0256", "appearance.segments must be in [0,256]")
	case "appearance.target must be a finite nonzero beam offset":
		return m.Label("editor.vfx.error.stripAppearanceTargetMustBeAFiniteNonzeroBeamOffset", "appearance.target must be a finite nonzero beam offset")
	case "appearance.coil and turns need a positive radius and nonzero signed turns in [-128,128], or both zero":
		return m.Label("editor.vfx.error.stripAppearanceCoilAndTurnsNeedAPositiveRadiusAnd", "appearance.coil and turns need a positive radius and nonzero signed turns in [-128,128], or both zero")
	case "a coiled beam needs at least two segments":
		return m.Label("editor.vfx.error.stripACoiledBeamNeedsAtLeastTwoSegments", "a coiled beam needs at least two segments")
	case "appearance.segments times capacity exceeds %d":
		return m.FormatLabel("editor.vfx.error.stripAppearanceSegmentsTimesCapacityExceeds", "appearance.segments times capacity exceeds {number}", localization.Args{"number": d.Args[0]})
	case "expected 1..%d triangles as triples of XYZ points":
		return m.FormatLabel("editor.vfx.error.surfaceExpected1TrianglesAsTriplesOfXYZPoints", "expected 1..{number} triangles as triples of XYZ points", localization.Args{"number": d.Args[0]})
	case "triangle %d needs finite vertices, edges and area":
		return m.FormatLabel("editor.vfx.error.surfaceTriangleNeedsFiniteVerticesEdgesAndArea", "triangle {number} needs finite vertices, edges and area", localization.Args{"number": d.Args[0]})
	case "surface needs a finite, positive area":
		return m.Label("editor.vfx.error.surfaceSurfaceNeedsAFinitePositiveArea", "surface needs a finite, positive area")
	case "vfx: unknown built-in texture %q":
		return m.FormatLabel("editor.vfx.error.texturesVfxUnknownBuiltInTexture", "vfx: unknown built-in texture {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "vfx: expected an 8-bit mask for %q":
		return m.FormatLabel("editor.vfx.error.texturesVfxExpectedAn8BitMaskFor", "vfx: expected an 8-bit mask for {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "layer %q: cannot clear a flipbook inherited from recipe %q":
		return m.FormatLabel("editor.vfx.error.documentLayerCannotClearAFlipbookInheritedFromRecipe", "layer {name}: cannot clear a flipbook inherited from recipe {name2}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0]), "name2": fmt.Sprintf("%q", d.Args[1])})
	case "layer %q: %w":
		return m.FormatLabel("editor.vfx.error.documentLayer", "layer {name}: {reason}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0]), "reason": w.diagnostic(d.Unwrap())})
	case "unknown parameter %q":
		return m.FormatLabel("editor.vfx.error.documentUnknownParameter", "unknown parameter {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "unknown layer index %d":
		return m.FormatLabel("editor.vfx.error.documentUnknownLayerIndex", "unknown layer index {index}", localization.Args{"index": d.Args[0]})
	case "unlock layer %q before editing it":
		return m.FormatLabel("editor.vfx.error.productionUnlockLayerBeforeEditingIt", "unlock layer {name} before editing it", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "select a layer first":
		return m.Label("editor.vfx.error.productionSelectALayerFirst", "select a layer first")
	case "select a layer linked to a local recipe":
		return m.Label("editor.vfx.error.productionSelectALayerLinkedToALocalRecipe", "select a layer linked to a local recipe")
	case "recipe %q already exists":
		return m.FormatLabel("editor.vfx.error.productionRecipeAlreadyExists", "recipe {name} already exists", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "unlock layer %q first":
		return m.FormatLabel("editor.vfx.error.productionUnlockLayerFirst", "unlock layer {name} first", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "select a recipe instance":
		return m.Label("editor.vfx.error.productionSelectARecipeInstance", "select a recipe instance")
	case "unlock the layer first":
		return m.Label("editor.vfx.error.productionUnlockTheLayerFirst", "unlock the layer first")
	case "choose a source and folder name":
		return m.Label("editor.vfx.error.productionChooseASourceAndFolderName", "choose a source and folder name")
	case "unknown layer %q":
		return m.FormatLabel("editor.vfx.error.productionUnknownLayer", "unknown layer {name}", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "layer %q already exists, choose a different folder":
		return m.FormatLabel("editor.vfx.error.productionLayerAlreadyExistsChooseADifferentFolder", "layer {name} already exists, choose a different folder", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "marker %q already exists":
		return m.FormatLabel("editor.vfx.error.productionMarkerAlreadyExists", "marker {name} already exists", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "close the gallery before saving":
		return m.Label("editor.vfx.error.assetsCloseTheGalleryBeforeSaving", "close the gallery before saving")
	case "no effect loaded":
		return m.Label("editor.vfx.error.assetsNoEffectLoaded", "no effect loaded")
	case "source missing. Save a copy":
		return m.Label("editor.vfx.error.assetsSourceMissingSaveACopy", "source missing. Save a copy")
	case "replace the asset in VFX layer %q and save first":
		return m.FormatLabel("editor.vfx.error.assetsReplaceTheAssetInVFXLayerAndSaveFirst", "replace the asset in VFX layer {name} and save first", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "replace %q in the VFX recipes and save first":
		return m.FormatLabel("editor.vfx.error.assetsReplaceInTheVFXRecipesAndSaveFirst", "replace {name} in the VFX recipes and save first", localization.Args{"name": fmt.Sprintf("%q", d.Args[0])})
	case "finish reviewing the VFX gallery before sharing another variation":
		return m.Label("editor.vfx.error.galleryFinishReviewingTheVFXGalleryBeforeSharingAnotherVariation", "finish reviewing the VFX gallery before sharing another variation")
	case "enter a name of 1 to 128 bytes":
		return m.Label("editor.vfx.error.galleryEnterANameOf1To128Bytes", "enter a name of 1 to 128 bytes")
	case "gallery full, discard a variation first":
		return m.Label("editor.vfx.error.galleryGalleryFullDiscardAVariationFirst", "gallery full, discard a variation first")
	case "choose a unique variation name":
		return m.Label("editor.vfx.error.galleryChooseAUniqueVariationName", "choose a unique variation name")
	case "unknown inspector field":
		return m.Label("editor.vfx.error.inspectorUnknownInspectorField", "unknown inspector field")
	case "enter a finite number":
		return m.Label("editor.vfx.error.inspectorEnterAFiniteNumber", "enter a finite number")
	case "unknown curve field %s":
		return m.FormatLabel("editor.vfx.error.inspectorcurveUnknownCurveField", "unknown curve field {field}", localization.Args{"field": d.Args[0]})
	case "set a collider on another layer first":
		return m.Label("editor.vfx.error.inspectoreventsSetAColliderOnAnotherLayerFirst", "set a collider on another layer first")
	case "add a world-space particle layer to use as the source":
		return m.Label("editor.vfx.error.inspectoreventsAddAWorldSpaceParticleLayerToUseAs", "add a world-space particle layer to use as the source")
	case "use #RRGGBB or #RRGGBBAA":
		return m.Label("editor.vfx.error.inspectorparametersUseRRGGBBOrRRGGBBAA", "use #RRGGBB or #RRGGBBAA")
	case "enter a grid side from 2 to 16":
		return m.Label("editor.vfx.error.inspectorproceduralEnterAGridSideFrom2To16", "enter a grid side from 2 to 16")
	case "stage preview entity is unavailable":
		return m.Label("editor.vfx.error.sceneStagePreviewEntityIsUnavailable", "stage preview entity is unavailable")
	case "selected entity has no animated joint %d":
		return m.FormatLabel("editor.vfx.error.sceneSelectedEntityHasNoAnimatedJoint", "selected entity has no animated joint {number}", localization.Args{"number": d.Args[0]})
	case "return to the working VFX preview first":
		return m.Label("editor.vfx.error.sceneReturnToTheWorkingVFXPreviewFirst", "return to the working VFX preview first")
	case "VFX environment must be empty, floor, auto or stage":
		return m.Label("editor.vfx.error.sceneVFXEnvironmentMustBeEmptyFloorAutoOrStage", "VFX environment must be empty, floor, auto or stage")
	case "a joint requires a stage entity":
		return m.Label("editor.vfx.error.sceneAJointRequiresAStageEntity", "a joint requires a stage entity")
	case "enter a nonnegative joint ID":
		return m.Label("editor.vfx.error.sceneEnterANonnegativeJointID", "enter a nonnegative joint ID")
	}
	return err.Error()
}
