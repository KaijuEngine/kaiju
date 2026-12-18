# Light sprites and tiles

In **Stage**, switch the viewport to **2D** and use the existing **Create Light**
command. It creates a point light. Select its marker or hierarchy entry and
change **Kind** in Details. The 3D viewport keeps its existing light command.
Camera effects remain in the Lighting workspace.

## Choose receivers

Create a **Sprite Lit** or **Sprite Normal Map** graph in Material Studio.
Save it and assign the resulting material to a Sprite Renderer or Tile Layer.
The drawing supplies its own image, UVs and sorting layer. The **Lighting**
parameter mixes the original color with the lit result. Default sprites
and unlit graphs keep their original colors.

For directional detail, supply a tangent-space normal texture with the
same layout as the source atlas. The neutral normal is approximately
RGB (128, 128, 255). The shader derives tangent directions from the
placed geometry and UVs, including rotation and mirrored frames.

## Shape the light

| Kind | Effect | Controls |
| --- | --- | --- |
| Global | Uniform ambient color | Color and Intensity |
| Point | Circular falloff in world XY | Radius and Height |
| Cone | Point falloff within a sector facing local +X | Radius, Height, full Angle in degrees and entity rotation |
| Polygon | Illuminates the interior of a custom outline | Height and a polygon [Shape 2D](shape2d.md) on the light entity |

Local lights shade the surface normal using their height above the XY
plane. Point and cone brightness also falls off as the square of the
remaining fraction of the radius. Polygon boundaries follow the entity
transform. Position the polygon light's origin where its rays should start.
Colors add in linear RGB. Color alpha multiplies Intensity.

**Layers** accepts comma-separated numeric sorting layers such as
`-1,0,3`. An empty value matches every sorting layer. A layer without
matching lights keeps the original sprite color. A layer with matching
lights receives their sum, including darkness outside the lit area.
Use a dim global light to keep shadowed areas visible.

## Cast shadows

1. Enable **Shadows** on a point, cone or polygon light.
2. On a blocking entity, add **Shape 2D** and **Occluder 2D**. Edit the
   shape with the Stage Shape tool. Edges and chains can cast shadows
   alongside closed shapes. Physics simulation is optional.
3. Set the occluder's **Opacity** between 0 and 1. Its **Layers** controls
   which receivers see the shadow independently of the light's filter.
4. Set light **Softness** to zero for hard edges. Increase it to widen the
   emitter in world units. Soft shadows sample nine rays across that width
   per lit pixel. Limit shadowed lights and outline complexity on large
   surfaces.

The caster blocks a ray once when it crosses the outline. Closed circles
and capsules use polygonal approximations. Global illumination passes
through all occluders. The Stage diagnostics view samples flat XY normals.

## Inspect a light

This example adds a light and a blocker to an empty Stage. It samples
linear illumination independently of the surface texture and camera
effects. The resulting components remain editable in Details.

```lua
local s=kaiju.stage.current()
s:create("light2d",{name="Lamp",position=vec3(0,0,0),
    fields={Kind="point",Radius=6,Height=2,Layers="0,7",Shadows=true}})
s:create("occluder2d",{name="Screen",position=vec3(1,0,0),
    fields={Opacity=.5,Layers="7"},
    components={shape2d={Kind="edge",Points={{0,-1},{0,1}}}}})
local q=kaiju.stage.lighting2d{point={2,0},layer=7,normal={0,0,1}}
assert(q.count==1 and q.lights[1].shadow==.5)
return q
```

Each row gives the emitter ID, final RGB contribution, shadow fraction
and a `filtered` flag. The default layer is 0 and the default normal faces
+Z. In game code, call `host.Lights2D().Contributions(point, layer, normal)`
on the host thread. For repeated samples, take a single
`host.Lights2D().Probe()` and call its `Contributions` method.

The renderer sends a separate read-only buffer to lit sprite shaders on
each active view. It captures transforms before submission and preserves
existing camera uniforms. Run `-integrationtest=sprite-lighting` on the
debug editor to check actual pixels for each emitter type, caster motion,
shadow softness, layer masks and a tangent-space normal.
