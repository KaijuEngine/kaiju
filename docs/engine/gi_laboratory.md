# GI laboratory

The laboratory lets you pick a surface in a 3D cutaway and see how light
reaches it. It runs inside Kaiju's debug integration runner. The CPU solves
diffuse transport on demand. Kaiju displays the result in a native window.
The analytic test fixtures have no project dependencies and use no saved
stages or material assets. Running the lab leaves game lighting unchanged.

## Launch

On Windows, double-click `tools\gi-lab.cmd` to build and launch. The
launcher uses a separate executable so it leaves your editor build intact.
To run manually from the checkout root, build the debug executable once.
Use the last command alone to reopen the lab.

```powershell
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../kaiju-gi-lab.exe ./
Pop-Location
.\kaiju-gi-lab.exe -integrationtest=gi-lab
```

On Linux and macOS, omit `.exe` and launch `./kaiju-gi-lab -integrationtest=gi-lab`.
Press **S** to save the complete 1280 × 720 lab frame to a timestamped PNG
in the working directory outside flight. **Esc** releases flight or closes
the window when the cursor is free.

## Fly around the room

Hold the right mouse button over the scene and move the mouse to look
around. While holding it, use **WASD** to fly, **Q** to descend and **E**
to climb. Hold **Shift** for speed or **Ctrl** for fine adjustments.
The wheel moves forward or back. Release the button to pick another patch.

Press **F** or click **Focus** to face the selected patch up close.
**R** or **Reset** returns to the last preset view. The camera can pass
through walls and objects, so you can also inspect the room from outside.
Use reset if you fly out of sight of the room.

During motion the lab previews the patch solution at half resolution on
each axis. It restores full resolution and per-pixel direct shadows after
you stop. The path tracer restarts for the new viewpoint when needed.
Camera changes leave the patch selection, sampled rays and lighting intact.

## First experiment

Click **Start guide** below the scene for an 11-step walkthrough. It resets
the experiment to **Two rooms** and tracks one tile on the far wall from
direct illumination through five bounces. Use **Next** and **Back** to
compare the same tile across steps. **Exit** leaves the controls at the
current step. Picking a new tile, flying or changing the experiment also
leaves the guide.

At step 8, click **0**, **1** and **2** in **Follow one light path**.
The highlighted line shows light arriving at the white ring. The other
segments fade so you can follow one fixed route. Changing the depth with
the arrow keys can choose an entirely different route.

At steps 10 and 11, watch where the same ray ends. The red dot marks
the closed door. The red extension shows the obsolete part of the cached
ray. The corrected ray ends at the door, and the right room goes dark.

## Explore freely

Hover over a control or inspector value for a short explanation. Move away or
click to dismiss it. Saved frames taken with **S** omit the tooltip.

1. Stay in **Two rooms**. Click the far wall in the right room. The gold
   outline marks the selected patch, a small tile with one lighting estimate.
2. Click **Direct** in the inspector. Only surfaces that see the lamp
   receive light. Click **Bounce 1** and then **Bounce 5**. Compare the
   fronts of the blocks and the ceiling.
3. Choose **Isolate** and click **Bounce 2**. This shows light that
   reflected from two other surfaces before reaching the visible surface.
   Increase exposure to see fainter bounces. The numbers stay in linear light.
4. Turn on **Light path**. Start at **L** on the lamp. Point **0** receives
   direct light. Each subsequent number marks another surface receiving
   reflected light. The last number is your selection. Use the left and
   right arrow keys to change the depth. This shows one contributing route,
   chosen by following a bright sample at each step. The full calculation
   adds all sampled contributions.
5. Return to **Cumulative** and **Bounce 5**. Choose **Closed**. The right
   room should go black. Choose **Stale links** to intentionally use
   open-door visibility for the indirect calculation while keeping the
   door closed for direct shadows. The residual glow is a light leak.
6. Choose **Error** and wait for 256 paths per pixel. The independent
   path tracer sees the closed door. Bright pixels reveal disagreement.
   Select **Lighting** and **Open** to restore the starting experiment.

## Reading the controls

| Control | What to look for |
| --- | --- |
| View / Reset | Cycle through right, left and center cutaways or return from free flight to the last preset. |
| Patches | Shows the grid. In Lighting it replaces smooth reconstruction and per-pixel direct shadows with the patch values. Toggle off to compare. |
| Rays | Shows up to 48 actual hemisphere samples. Blue ends at geometry. Gold escapes the front opening. Red shows the part of a stale sample beyond its current blocker. |
| One ray | Use the arrow keys or inspector arrows to step through every sample. **Follow hit** selects the patch it landed on, including a patch hidden from the camera. |
| Connections | Up to twelve other patches that send the most light to the selection. Thickness represents their relative contribution. Click a donor in the inspector to select it. |
| Light path | **All** shows the full route. A numbered stop reveals its paint, the incoming sample and its share of the layer. At reflected stops, **Inspect this ray** jumps to that tile and replays its sample in isolation at the matching bounce depth. |
| Light per bounce | Each bar shows one bounce's outgoing luminance at the patch center. The longest bar sets the scale for this patch. Click any bar to change depth. |
| Paint and Normals | Inspect surface color without illumination or the XYZ direction of each surface mapped to RGB. |
| Path trace and Error | Compare continuous light paths with the patch estimate. Error displays absolute per-channel differences. Mean error is measured before exposure, tone mapping and overlays. |
| Paint color and light arrows | Change the left wall color or move the emitter. Existing visibility links can be reused. The figure control moves geometry and forces a rebuild. |
| Patch size and ray count | Swap between 20 and 40 cm maximum tile widths and 48 or 192 samples per patch. Compare noise, CPU time and error. |

The four path overlays are mutually exclusive. Click the active one again to
hide it. They draw through geometry so that hidden paths remain inspectable.
**HIDDEN** means another surface obscures the selected patch center from this
camera. **OFF VIEW** means the patch center is outside the picture. Press
**F** to find it again.
Connection and light path lines join patch centers. **One ray** shows the
exact intersection. The inspector and overlays always describe the patch
solver, even when viewing the reference.

### What does a sample's percentage mean?

Suppose stop 1 says that ray 30 supplies 2% of the layer. At this tile,
the solver adds light arriving from every sampled direction, multiplies by
the tile's paint color and divides by the number of rays. Ray 30 accounts
for 2% of that first bounce's brightness here. At stop 0 the samples come
from the lamp instead. Each stop has its own total. The bars above always
refer to the last patch in the route.

## Other experiments

- **Cornell box** shows color transfer from opposing walls onto neutral blocks.
- **Flashlight** moves a narrow beam. Look for bright regions missed by coarse patches.
- **Hidden emitter** lights the room from the open face outside the picture.
- **Sun shaft** uses a narrow directional lobe on a rectangular source to
  approximate light entering from the side.
- **Moving figure** moves a box mannequin in steps. Inspect changing shadows.
- **Thin wall** repeats the doorway test with a 2 cm partition.

## What the numbers mean

Each rectangular face owns a separate grid. At each patch center the solver
casts cosine-weighted rays and remembers the first patch hit or an escape.
Direct lighting averages 64 area-light samples per patch. Each bounce
averages the previous layer over the stored directions, counting misses as
black, then multiplies by the receiving patch's diffuse reflectance.
Smooth mode interpolates indirect light within each face and uses 32
direct samples per visible pixel. Shadow boundaries, hidden patch centers
and small sources are useful places to look for approximation error.

The progressive reference samples continuous positions along random paths.
It shares the geometry, area-light model and five-bounce limit but never
uses patch links. Results appear at 4, 16, 64 and 256 paths per pixel.
Finite sampling still contributes noise to the error view. Changing the scene
or camera restarts the reference. The 896 × 448 image is a cutaway with an open
front, diffuse surfaces and no sky or specular transport.

The bottom row times visibility construction, patch relighting and camera
sampling separately on the CPU. Patch slots include faces hidden by adjacent
geometry. These are experiment timings. They exclude UI drawing, GPU upload
and path tracing. For the production renderer see [hardware ray tracing](ray_tracing.md).

## Reproduce the checks

Run `go test -count=1 ./integration_testing/gilab` from `src` for deterministic
visibility, energy, reference and interaction checks. To drive the native
window through the controls and save screenshots, run this from the root
with a fresh output directory. Leave the window alone until it exits.

```powershell
$env:KAIJU_GI_LAB_CAPTURE = Join-Path $env:TEMP ("kaiju-gi-" + [guid]::NewGuid())
try {
    .\kaiju-gi-lab.exe -integrationtest=gi-lab
    Write-Output $env:KAIJU_GI_LAB_CAPTURE
} finally {
    Remove-Item Env:KAIJU_GI_LAB_CAPTURE
}
```
