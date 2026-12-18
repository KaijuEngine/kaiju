# Geometry and rigs in Sprite Studio

Open a texture or sprite definition. Choose **Geometry** or **Rig** above the region properties. **Done** returns to the ordinary region tools. For a portrait with interchangeable eyes, hairstyles or outfits, use **Layers** and save a variation directly. Variation editing does not create a rig or display bone controls.

## Make a mesh

1. Pick a region on the left or use the **Layer** arrows in the properties panel. The canvas isolates that target. A region uses the top left of its visible rectangle as the origin. A layer places the same rectangle in the shared canvas using its offset, pivot and trim. Coordinates are pixels, positive right and down.
2. In **Geometry**, enter the number of grid cells across and down. **Generate** creates two triangles per cell. A 2 by 2 grid gives nine vertices, numbered from 1 across each row. Each mesh binds to its target by stable ID. Remove an existing mesh before generating a replacement.
3. Drag vertices, or enter local pixel coordinates and press Enter. Use **+ Vertex** to append a point from the coordinate fields. **Remove last** works on an unused last vertex.
4. Select a triangle using **Prev** or **Next**. Enter three vertex numbers, or use **Pick 3** and click the vertices on the canvas. Choose **Replace**, **Add** or **Delete**. Each face must have three distinct, noncollinear vertices. Keep at least one face. Delete animation channels that reference a vertex or mesh before removing it.

## Bind the art

- Under **Rig → Bones**, **+ Bone** starts a root, then adds children to the selected bone. Drag the start or end handle, or enter its canvas coordinates. Set **Parent #** to another bone number, or 0 for a root. The hierarchy cannot contain cycles.
- **Set limits** constrains the local rotation in clockwise degrees. To aim at a point, enter target X and Y, use one link for aim or two for reach with the parent, and enter a mix from 0 to 1. Choose **Apply IK**. For a two-link chain, **Flip bend** chooses the other solution.
- Add an attachment with **+ Point**. Name the socket and set the attached bone number and bind position. Its pink handle follows the bone in the preview.
- Under **Weights**, choose **Auto weight** to assign influences from nearby bones. Pick a bone and vertex to see their percentage. Blue marks low influence and orange marks high influence. Set strength from 0 to 1 and radius in source pixels. Toggle **Paint** and drag across vertices, or use **Set vertex** on one point. Other influences share the remaining weight. A sole influence always gets 100% unless erased with zero. **Normalize** balances nonempty rows. Unweighted vertices stay rigid.

## Animate and preview

1. Under **Motion**, choose **+ Clip**, enter its duration in seconds and set the time. Choose a bone and enter a rotation or XY translation. **Key bone** records those values. Choose a vertex and enter XY shifts for **Key vertex**. Vertex shifts happen before skinning. Key both channels at zero and again at another time to see interpolation.
2. Use the key arrows to jump between authored times. The highlighted key buttons mark exact keys. Set another value at that time to replace a key, or choose the adjacent **Remove**. **Play** previews the clip and **Loop** repeats it. Compare the deformed image with **Bind pose**, or turn off **Show guides**.
3. For a preview mix, enter the second clip number and mix under **Blend**. Use **Add** for an additive clip. Mix runs from 0 to 1. Clip number 0 disables that input. The mix is local to the preview.
4. Under **Poses**, add a reusable pose and set offsets per bone or vertex. **Drive pose** binds a named scalar parameter with a default strength. The pose page isolates that pose at full strength. Motion preview uses parameter defaults.

Scroll the properties panel to reach additional fields. Wheel over the canvas to zoom and middle-drag to pan. Escape cancels a pending stroke or triangle pick. Undo and redo operate on full strokes. Save writes the sprite definition and leaves source images untouched. Keep layer and region IDs when updating artwork. A reduced source rectangle must still contain its bind vertices.
