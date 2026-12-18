# Compose sprites in Stage

Switch the [Stage](stage.md) viewport to **2D** and choose **Compose sprites in 2D** on the toolbar. Three menus replace the transform tools while you compose. **Stop** or Escape returns to your previous tool. You can pan with the middle mouse button and zoom with the wheel.

## Select and place artwork

- Click a sprite to select it. Drag its body to move it. Dragging one of several selected sprites moves them together.
- Drag a rectangle from empty space to select sprites it touches. For a full-screen background use **Pick → Start box over a sprite** before dragging.
- Hold Shift to add or Ctrl / Command to toggle a selection. Alt + click repeatedly to step through overlapping sprites in draw order. **Pick → Select behind** cycles on the next click.
- **Pick → Ignore transparent pixels** uses source alpha, tint alpha and opacity for point selection. It follows atlas regions, flips and repeats. The default pick uses the whole trimmed rectangle. If the source image cannot be decoded, selection falls back to that rectangle. A custom shader's effects on transparency are outside this test.

The layers button beside the tool opens the Stage draw order. Locked and isolated-out sprites cannot be picked. Visible locked sprites can still serve as alignment guides. To protect locked objects, a lock on a parent or child prevents moving that hierarchy with Compose.

## Adjust one sprite

| Handle | Edit |
| --- | --- |
| Cyan corner | Scale around the opposite corner. Hold Shift to keep proportions. |
| Amber cross | Relocate the entity origin while holding the sprite artwork in place. |
| White dot | Rotate around the pivot on the local Z axis. |

Moving the amber cross sets **Override Pivot** and **Pivot** on the Sprite Renderer. The coordinates use pixels from the original, untrimmed top left. The shared region in [Sprite Studio](sprite_studio.md) stays unchanged. Other components and child entities follow the entity transform. Repeated backgrounds use the original tile for their handles.

Each drag is one undoable edit. Leaving the viewport during a drag cancels it. Save the Stage to keep changes.

## Arrange a selection

**Arrange** aligns left, right, top, bottom or matching centers within the selection's combined visible bounds. Rotated sprites use the outer edges of their projected rectangles. With at least three sprites, **Equal horizontal gaps** and **Equal vertical gaps** keep the outside pair in place and distribute the remaining sprites by the spaces between their edges.

## Guides and snapping

Movement starts freeform. Under **Snap** toggle individual targets. A pink line shows the active alignment. Hold Ctrl / Command after starting a drag to bypass snapping temporarily.

| Target | Behavior |
| --- | --- |
| Sprite edges | Match the moving bounds to nearby edges, including adjacent edges. |
| Sprite centers | Match horizontal and vertical centers independently. |
| Camera frame | Use the green frame and center of the main orthographic camera. Pin an aspect in the Stage camera preview to compose for that output. |
| Rotation | Round the local Z angle to the rotation increment in Settings. The fallback is 15 degrees. |
| Grid | Round the lower-left corner or dragged handle to the translation increment in Settings. The fallback is one world unit. |

Use **Add vertical guide** or **Add horizontal guide**, then click in the viewport. The guide attracts nearby edges, centers and handles. **Clear guides** removes these temporary Stage aids. Guides and nearby alignments take precedence over grid rounding. The actual entity position remains editable in Details at any precision.
