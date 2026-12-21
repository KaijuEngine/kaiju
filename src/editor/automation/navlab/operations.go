// Package navlab exposes a private in-memory navigation runtime to automation.
// It accepts world geometry directly, independent of a Stage or graphics device.
package navlab

import (
	"slices"
	"strings"

	"kaijuengine.com/automation/session"
)

type operation struct {
	session.Operation
	session.Schema
}

func op(key string, effect session.Effect, fields, example, description string) operation {
	name := "navigation." + key
	example = "kaiju." + name + example
	schema := session.Schema{Parameters: []session.Field{}, Example: "return " + example, Returns: "table"}
	for _, param := range strings.Fields(fields) {
		name, typ, _ := strings.Cut(param, ":")
		schema.Parameters = append(schema.Parameters, session.Field{Name: strings.TrimSuffix(name, "?"), Type: typ, Optional: strings.HasSuffix(name, "?")})
	}
	return operation{session.Operation{Name: name, Effect: effect, Bind: true, Usage: example + " " + description}, schema}
}

const (
	read         = session.Read
	command      = session.Command
	endpoints    = "start:number[] goal:number[] profile?:string"
	routeExample = "{start={1,0,2},goal={19,0,2}}"
)

var methods = []operation{
	op("overlay", command, "visible?:boolean profile?:string start?:number[] goal?:number[] action?:string panel?:boolean tab?:string collapsed?:boolean xRay?:boolean minY?:number maxY?:number walk?:boolean swim?:boolean edges?:boolean tiles?:boolean regions?:boolean portals?:boolean cuts?:boolean silhouettes?:boolean dirty?:boolean paths?:boolean agents?:boolean clearance?:boolean avoidance?:boolean nodes?:boolean heightfield?:boolean compact?:boolean contours?:boolean detail?:boolean tileCache?:boolean bvTree?:boolean connectivity?:boolean sectors?:boolean", "{tiles=true,start={12,0,2},goal={20,0,2}}", "Show or patch Stage navigation. Actions bake, rebuild, clear, clearProbe and pick (editor). Use panel, collapsed and tab (surfaces, planner or baker) for Stage controls. minY/maxY isolate floors, zero both to reset. Run last in a separate script. Poll overlay_status then capture viewport in editor or navigation headlessly. No Stage writes."),
	op("overlay_status", read, "", "()", "Inspect the Stage overlay, profile, current path, distance and bake state. Wait for ready and check error."),
	op("stage", read, "", "()", "Inspect the current Stage navigation inputs, profiles, cuts, links, silhouette IDs and saved cache status. Includes unsaved edits. Discover components with kaiju.stage.components{query='Navigation'}."),
	op("bake_stage", command, "sectors?:table[]", "()", "Bake the current Stage into the session preview. Includes unsaved changes, owner bindings and water. Optional sectors={{x=0,z=0}} for streamed Stages. Use navigation.probe, summary, set_silhouette or polygons next. Stage save separately cooks the persistent asset."),
	op("probe_stage", read, endpoints+" budget?:integer", routeExample, "Probe the current Stage, including unsaved changes and initial silhouettes. Preserves the session preview. Optional budget defaults to 4096."),
	op("bake", command, "floor?:number[] faces?:table[] cuts?:table[] links?:table[] profiles?:table[] current?:number[] sectorSize?:integer sectors?:table[]", "{floor={0,0,20,4,0}}", "Incrementally bake and open isolated session geometry. Floor is {minX,minZ,maxX,maxZ,y}. Faces use {points={a,b,c},area='walk'|'solid'|'swim',depth={d1,d2,d3}}, upward winding. Static cuts use {center=vec3(),half=vec3(1,1,1),rotation=vec3()}. Links use {start=a,['end']=b,radius=.5,bidirectional=true}. Profiles default to {{name='human',radius=.2,height=1,step=.11,grade=1.1,speed=2,swimSpeed=1.4}}. Optional XZ current, sectors={{x=0,z=0}}, sectorSize=64. Discards previous simulation and checkpoint on success."),
	op("open", command, "sectors?:table[]", "()", "Reopen the current immutable bake without dynamic state. Optional resident sectors enable streaming."),
	op("reset", command, "", "()", "Release all navigation data for this session."),
	op("summary", read, "", "()", "Report profiles, tile and layer counts, memory, revision, active IDs, residency and checkpoint availability."),
	op("polygons", read, "min?:number[] max?:number[] profile?:string offset?:integer limit?:integer", "{profile='human',limit=64}", "Page through active polygons in overlapping tiles. Optional world bounds. Zero-based offset, limit up to 1024."),
	op("tiles", read, "offset?:integer limit?:integer", "{limit=64}", "Page through baked tile fingerprints, layers, clearance groups and residency."),
	op("regions", read, "profile?:string offset?:integer limit?:integer", "{limit=64}", "Inspect the streaming region graph with exits, bounds and anchors. Region indices start at zero."),
	op("corridor", read, endpoints, routeExample, "Inspect coarse streaming crossings between two points, including sectors outside resident detail. Dynamic obstacles affect the detailed route."),
	op("silhouette", read, "id:string", "{id='gate'}", "Inspect an obstacle's local pose, effective world box, owner, enabled flag and current blocking state. A suspended box has zero extents."),
	op("owner", read, "id:string", "{id='door'}", "Inspect the last supplied world pose and active state of a silhouette owner."),
	op("stream", command, "sectors:table[]", "{sectors={{x=1,z=0},{x=2,z=0}}}", "Replace resident detail on a streamed mesh. Preserve logical requests, agents and cuts."),
	op("request", command, endpoints, routeExample, "Start a budgeted path search and return its request ID. Use step then result."),
	op("result", read, "request:integer", "{request=1}", "Read status, version and points for a path request."),
	op("set_position", command, "request:integer position:number[]", "{request=1,position={3,0,2}}", "Update the live position for replanning."),
	op("cancel", command, "request:integer", "{request=1}", "Release a path request."),
	op("probe", command, endpoints+" budget?:integer", routeExample, "Apply pending cuts and run one temporary request with a search budget, default 4096. Steps all searches. Use request for resumable work."),
	op("trace", command, endpoints, routeExample, "Finish an offline path on resident detail and return points and per-segment area names. Steps resident searches."),
	op("bake_path", command, "stops:table[] loop?:boolean profile?:string", "{stops={{id='a',position={1,0,2}},{id='b',position={19,0,2}}}}", "Bake a timed itinerary on resident detail. Optional wait in world minutes and activity per stop. Returns path and crossed sectors."),
	op("project", read, "position:number[] profile?:string", "{position={3,0,2}}", "Project a position onto nearby resident polygons."),
	op("check", read, endpoints, routeExample, "Check a segment against silhouettes and constrained movement against the active surface."),
	op("step", command, "ticks?:integer dt?:number budget?:integer colliders?:table[]", "{ticks=60,dt=1/60,budget=128}", "Step the planner and agents for 1..600 ticks. dt in seconds, budget in node expansions per tick. Optional colliders are Box3D boxes {center,half,rotation} in world space, including the floor, for this call only."),
	op("apply", command, "", "()", "Flush queued layer rebuilds before inspection."),
	op("set_owner", command, "id:string position:number[] rotation?:number[] scale?:number[] active?:boolean", "{id='door',position={10,0,2}}", "Create or move a silhouette owner. Rotation in degrees, scale defaults to ones, active defaults to true."),
	op("set_silhouette", command, "id:string box?:table owner?:string enabled?:boolean remove?:boolean", "{id='gate',box={center={10,.5,2},half={.2,1,3}}}", "Set a world-space oriented box with optional rotation, owner and enabled state. Omit box to toggle by ID or owner. remove=true unbinds and removes a box."),
	op("water_walkway", command, "id:string faces?:table[]", "{id='ice',faces={{{0,0,0},{1,0,1},{1,0,0}}}}", "Make water walkable at the supplied triangle surface. Omit faces to remove."),
	op("move_to", command, "id:string "+endpoints, "{id='a',start={1,0,2},goal={19,0,2}}", "Move a simulated agent from its feet position using the navmesh motor, steering and avoidance."),
	op("nav_status", read, "id:string fraction?:number", "{id='a'}", "Inspect a simulated agent's status, velocity, yaw, position and route. Optional display interpolation fraction 0..1."),
	op("set_speed", command, "id:string speed:number", "{id='a',speed=3}", "Override an agent's land speed for the next tick."),
	op("correct", command, "id:string position:number[]", "{id='a',position={1,0,2}}", "Correct an agent's position and replan."),
	op("observers", command, "observers?:number[][]", "{observers={{1,0,2}}}", "Set observers for distance-based update cadence. Omit for full-rate movement."),
	op("cancel_move", command, "id:string", "{id='a'}", "Cancel movement and its path request."),
	op("capture", command, "", "()", "Checkpoint agents, cuts, pending searches and resident sectors in this session. Replaces the previous checkpoint."),
	op("restore", command, "", "()", "Restore the saved simulation checkpoint, including its original detail window."),
}

func Operations() []session.Operation {
	ops := make([]session.Operation, 0, len(methods))
	for _, m := range methods {
		ops = append(ops, m.Operation)
	}
	return ops
}

func lookup(name string) *operation {
	i := slices.IndexFunc(methods, func(m operation) bool { return m.Name == name })
	if i < 0 {
		return nil
	}
	return &methods[i]
}

func Describe(name string) session.Schema {
	if m := lookup(name); m != nil {
		return m.Schema
	}
	return session.Schema{}
}
