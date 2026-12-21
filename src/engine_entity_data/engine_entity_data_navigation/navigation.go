// Package navdata defines the Stage bindings used by the navigation baker
// and the fixed-step navigation service. Static inputs are consumed at bake time.
package navdata

import (
	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/matrix"
)

type NavigationSettings struct {
	DefaultProfile string `default:"walker" tip:"Default profile for agents without a profile override."`
	SectorSize     int    `tip:"Sector width in metres, a multiple of 16. Zero disables streaming."`
	LayerMask      uint32 `default:"4294967295" tip:"Include navigation geometry sharing at least one of these bits."`
	Budget         int    `default:"128" tip:"Polygon expansions per fixed simulation tick."`
}
type NavigationProfile struct {
	Name      string  `default:"walker" tip:"Unique name referenced by agents and routes."`
	Radius    float32 `default:"0.2" tip:"Horizontal clearance in metres."`
	Height    float32 `default:"1" tip:"Total clearance in metres."`
	Grade     float32 `default:"1.1" tip:"Maximum rise divided by run."`
	Step      float32 `default:"0.11" tip:"Maximum step height in metres."`
	Speed     float32 `default:"2" tip:"Walking speed in metres per second."`
	SwimSpeed float32 `tip:"Swimming speed in metres per second. Zero disables swimming."`
}
type NavigationSurface struct {
	Role     string `default:"walkable" tip:"walkable, obstacle or ignore"`
	Source   string `default:"mesh" tip:"mesh, collision or provider"`
	Provider string `tip:"Registered geometry provider name for a provider source."`
	Layer    uint32 `default:"1" tip:"Navigation layer bits."`
}
type NavigationCut struct {
	Layer uint32 `default:"1" tip:"Permanently exclude the transformed unit box on these navigation layers."`
}
type NavigationWater struct {
	Layer   uint32      `default:"1" tip:"Navigation layer bits for the transformed unit XZ plane."`
	Depth   float32     `default:"2" tip:"Distance from surface to bed in metres."`
	Current matrix.Vec2 `tip:"World XZ current in metres per second."`
}
type NavigationSilhouette struct {
	Owner    engine.EntityId `tip:"Optional moving owner. Bind the volume relative to its initial pose."`
	Disabled bool            `tip:"Start with the passage open."`
	Layer    uint32          `default:"1" tip:"Navigation layer bits. Zero uses the default layer 1."`
}

// Included preserves the default layer for previously authored and zero-value Go bindings.
func (p NavigationSilhouette) Included(mask uint32) bool {
	return max(p.Layer, 1)&mask != 0
}

type NavigationAgent struct {
	Profile    string          `tip:"Profile name, or blank to inherit the Stage default."`
	FeetOffset matrix.Vec3     `tip:"World-space offset from the entity origin to the agent's feet."`
	Collision  bool            `tip:"Use Box3D collision queries in addition to the navigation mesh."`
	Route      engine.EntityId `tip:"Optional NavigationRoute to follow on load."`
}
type NavigationLink struct {
	Target        engine.EntityId `tip:"Entity marking the other end of the connection."`
	Radius        float32         `default:"0.5" tip:"Endpoint search radius in metres."`
	Bidirectional bool            `default:"true" tip:"Allow reverse traversal."`
	Layer         uint32          `default:"1" tip:"Navigation layer bits."`
}
type NavigationRoute struct {
	Loop    bool   `tip:"Return to the first child after reaching the last child."`
	Profile string `tip:"Use this profile while following the immediate children in order."`
}

func DefaultSettings() NavigationSettings {
	return NavigationSettings{DefaultProfile: "walker", LayerMask: ^uint32(0), Budget: 128}
}
func DefaultProfile() NavigationProfile {
	return NavigationProfile{Name: "walker", Radius: .2, Height: 1, Grade: 1.1, Step: .11, Speed: 2}
}
func (p NavigationProfile) Profile() nav.Profile {
	return nav.Profile{Name: p.Name, Radius: p.Radius, Height: p.Height, Grade: p.Grade, Step: p.Step, Speed: p.Speed, SwimSpeed: p.SwimSpeed}
}

// These Init-only bindings construct the service returned by Stage.Load.
func (NavigationSettings) StageNavigationBinding()   {}
func (NavigationWater) StageNavigationBinding()      {}
func (NavigationRoute) StageNavigationBinding()      {}
func (NavigationSilhouette) StageNavigationBinding() {}
func (NavigationAgent) StageNavigationBinding()      {}

// Load the baked asset and dynamic bindings before gameplay initialization.
func (NavigationSettings) EntityDataInitPhase() engine.EntityDataPhase   { return -400 }
func (NavigationWater) EntityDataInitPhase() engine.EntityDataPhase      { return -300 }
func (NavigationRoute) EntityDataInitPhase() engine.EntityDataPhase      { return -300 }
func (NavigationSilhouette) EntityDataInitPhase() engine.EntityDataPhase { return -200 }
func (NavigationAgent) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhaseNavigationAgent
}

func (p NavigationSettings) Init(e *engine.Entity, h *engine.Host) {
	h.StartNavigation(e, p.DefaultProfile, p.LayerMask, p.Budget)
}
func (NavigationProfile) Init(*engine.Entity, *engine.Host) {}
func (NavigationSurface) Init(*engine.Entity, *engine.Host) {}
func (p NavigationCut) Init(e *engine.Entity, h *engine.Host) {
	if build.Ai_driver && h.Navigation() != nil {
		h.Navigation().RecordStaticCut(p.Layer, e)
	}
}
func (p NavigationLink) Init(e *engine.Entity, h *engine.Host) {
	if build.Ai_driver && h.Navigation() != nil {
		h.Navigation().RecordStaticLink(p.Layer, e, p.Target, p.Radius, p.Bidirectional)
	}
}
func (p NavigationWater) Init(e *engine.Entity, h *engine.Host) {
	if n := h.Navigation(); n != nil {
		n.AddWater(e, p.Layer, p.Depth, p.Current)
	}
}
func (p NavigationRoute) Init(e *engine.Entity, h *engine.Host) {
	if n := h.Navigation(); n != nil {
		n.AddRoute(e, p.Profile, p.Loop)
	}
}
func (p NavigationSilhouette) Init(e *engine.Entity, h *engine.Host) {
	if n := h.Navigation(); n != nil && p.Included(n.LayerMask()) {
		n.AddSilhouette(e, p.Owner, !p.Disabled)
	}
}
func (p NavigationAgent) Init(e *engine.Entity, h *engine.Host) {
	if n := h.Navigation(); n != nil {
		n.AddAgent(e, p.Profile, p.FeetOffset, p.Collision, p.Route)
	}
}

func Bindings() []any {
	return []any{NavigationSettings{}, NavigationProfile{}, NavigationSurface{}, NavigationCut{}, NavigationWater{}, NavigationSilhouette{}, NavigationAgent{}, NavigationLink{}, NavigationRoute{}}
}

func init() {
	// Discovery recognizes concrete calls and omits duplicate generated hooks.
	engine.RegisterEntityData(NavigationSettings{})
	engine.RegisterEntityData(NavigationProfile{})
	engine.RegisterEntityData(NavigationSurface{})
	engine.RegisterEntityData(NavigationCut{})
	engine.RegisterEntityData(NavigationWater{})
	engine.RegisterEntityData(NavigationSilhouette{})
	engine.RegisterEntityData(NavigationAgent{})
	engine.RegisterEntityData(NavigationLink{})
	engine.RegisterEntityData(NavigationRoute{})
}
