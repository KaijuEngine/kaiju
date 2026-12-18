# Framing a 2D scene

Add a Camera in Stage and set **Type** to **CameraTypeOrthographic**. Mark the camera **Is Main Camera** to use it in Play. Keep it on the positive Z side of an XY scene, facing the scene. Configure framing in the camera's existing Details panel.

## Compose for different displays

Set **Reference Width** and **Reference Height** together in pixels, for example 1920 × 1080. Selecting the camera shows a preview at the reference aspect. In the Stage viewport's view menu, pin **16:9**, **4:3** or **9:16** to see the main camera at 1280 × 720, 1024 × 768 or 720 × 1280. Pick the same entry again to unpin. Pinning leaves the saved camera unchanged.

Enable **Frame Guides** to see thirds. Set **Safe Area** to a fraction per edge, such as 0.05 for a 5% inset. Zero hides the inset. Both overlays follow the visible picture inside any bars. They appear only in Stage UI and leave the camera output clean. The safe area is a design guide. It does not move scenery or constrain HUD layout.

For a visual novel, try a reference of 1920 × 1080, **Height** of 9 world units, **Width** of 16 and **Fit Height**. The actors keep their height across displays. Check a portrait preview to see which actors need new positions, then use **Fit Expand** if both must always fit. Leave **Pixel Perfect** off for continuous motion.

| Fit Mode | Behavior |
| --- | --- |
| 0 · Fit Legacy | Preserve the existing Width and Height behavior. Fit Viewport opts into expansion. With Pixel Perfect and no Fit Viewport, use letterboxing. |
| 1 · Fit Expand | Keep the whole composition visible and reveal more on the longer axis. |
| 2 · Fit Height | Keep world height and adapt width. |
| 3 · Fit Width | Keep world width and adapt height. |
| 4 · Fit Crop | Fill the output and crop excess world area. |
| 5 · Fit Letterbox | Keep the composition and fill unused pixels with black. HUD layers still span the window. |

With Pixel Perfect off, **Width** and **Height** are world units. When a reference is present, one authored extent determines the other from the reference aspect. With both extents zero, the reference dimensions divided by **Pixels Per Unit** determine the world size. Leave both reference dimensions zero for automatic sizing. Existing perspective cameras ignore the 2D settings.

## Pixel art

For a 320 × 180 game at 20 pixels per unit, set those reference dimensions, **Pixels Per Unit** to 20 and **Fit Mode** to **Fit Letterbox**. Enable **Pixel Perfect** and **Integer Scale**. This shows 16 × 9 world units. At 800 × 480 the picture occupies 640 × 360, centered with 80 pixels on each side and 60 above and below. **Overscan** instead chooses the smallest whole scale that covers the window, cropping the image at its edges. Windows smaller than the reference crop at 1×. Fit Crop also rounds up with integer scaling.

Pixel Perfect takes its world extents from the reference pixels when set. It disables temporal jitter and selects nearest presentation. Match sprite density to the camera and use nearest sampling for pixel art. Rotations and fractional object scales can still move edges off the pixel grid.

- **Snap Camera** rounds the camera's displayed XY position to the design grid.
- **Snap Sprites** rounds sprite pivots for that camera. Individual Sprite Renderers can enable **Pixel Snap** using the source density when camera sprite snapping is off.

The options work independently. Entity transforms, animation and physics keep their continuous positions. Camera ray casts use the visible rectangle, including its offset. To ignore clicks in the bars, test the cursor against the camera's viewport before casting.

## Verify the result

Use `stage.framing` to inspect visible world bounds, viewport, safe area and scale at a particular output size. In an attached editor, `kaiju.viewport.camera{width=800,height=480}` pins a custom size. Capture `camera_preview` for the world image. For headless captures, choose the camera by name or ID and set the same dimensions. Use `production` to verify the final materials and rendering. See [automation](automation.md) for the available capture targets.
