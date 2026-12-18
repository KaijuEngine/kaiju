# Streaming tile layers

Use streaming for large maps where the camera sees a small part of a layer. Keep it disabled on small maps if you want every occupied chunk ready immediately. Set **Stream** independently for each **Tile Layer** in Stage Details and save Stage.

## Inspect the working area

1. Choose **Paint Tiles → More → Chunks**. Hover in the viewport. The gold outline follows the current 32 × 32 chunk, green marks neighboring resident chunks and gray marks empty or unloaded neighbors. The overlay covers two chunks in each direction, even when zoomed out.
2. Read the chunk coordinate, resident count, total occupied chunks, cumulative mesh builds and mesh payload beside the cell readout. Pan the camera or move the Grid to change the working set. Chunk coordinates follow the logical grid for every projection. For example, x = −1 belongs to chunk −1 and x = 32 belongs to chunk 1.
3. Choose **Solo** to inspect the selected tile layer. Other tile layers hide temporarily. Free sprites remain visible. Choose **Solo** again or leave painting to restore the other layers. Visibility settings, locks and saved cells stay intact.

Stage and Play use the same loading policy. Stage reads the complete saved cell list when opening a layer. The renderer keeps compact, in-memory records for every occupied chunk. It builds cell maps and GPU batches on demand when the chunk's transformed artwork bounds enter any enabled world camera, including split panes and pinned previews. Bounds include overhanging artwork and all clip poses. When the last camera leaves, the renderer releases the chunk's batches and keeps its records. This design still pays the initial cost of reading the Stage file and validating its cell list.

## Bulk edits

**Rect** paints up to 1,048,576 cells per drag. Choose one tile, then drag between opposite corners. **More → Clear** can span a larger empty area because it visits only occupied cells. A clear operation can remove up to 1,048,576 cells. Both commands include the endpoints, work across negative coordinates and create one undo entry for the changed cells. Invalid or oversized requests leave the entire selection intact.

The painting tool keeps a complete editable map for the active layer. Large fills, undo history and saving can require more memory than the rendered chunks alone. Use smaller selections when editing dense maps on memory-constrained machines. For offscreen or scripted changes, see [tile layer runtime edits](../engine/tilemap.md#runtime-edits).

## Navigation hints

In [Sprite Studio → Tileset](sprite_tilesets.md), add metadata named `navigation` and `cost` to a tile. For example, put `road` and `0.5` on a road, or `water` and `-1` on a canal. A negative cost marks the cell blocked. Missing, nonnumeric or nonfinite costs default to 1. Tags are optional and case-sensitive.

With **Chunks** enabled, hover over a painted cell to inspect these hints. The project decides which layers, tags and costs apply to an actor. Navigation metadata is independent of collision shapes. Occupied cells expose the same values through `stage.tile`, `game.tile` and `Layer.Navigation`, even when their artwork is unloaded.

## Measuring a map

`kaiju.game.tiles{id="Ground"}.stats` reports logical chunks, resident chunks, draw batches and the cumulative loads, evictions and mesh builds for this layer. One chunk can require several batches when projected rows or overlapping art must be drawn in a particular order.

The `tile-streaming` native integration test measures a 259-chunk map. It starts with 3 resident chunks and changes a terrain cell at x = 32. The rule on x = 31 changes its neighbor across the seam. Exactly two batches rebuild and the unrelated mesh stays in place. An edit at x = 16,000 adds no mesh until the camera reaches that chunk. The test also checks the rendered pixel after re-entry on each projection.

| Point in the test | Resident chunks | Total mesh builds | Packed cell bytes | Mesh bytes |
| --- | ---: | ---: | ---: | ---: |
| Initial view | 3 | 3 | 2,072 | 1,368 |
| Boundary edit and distant write | 3 | 5 | 2,080 | 1,824 |
| Camera over distant edit | 1 | 6 | 2,080 | 456 |
| Parent moved back into view | 3 | 9 | 2,080 | 1,824 |
| Layer hidden by isolation | 0 | 9 | 2,080 | 0 |

These measurements count packed records and resident vertex/index payloads. They exclude texture data, allocator padding, temporary edits, the Stage document and GPU resources awaiting retirement.

Run the benchmark from `src` to compare changing two cells within a full unloaded chunk and across two neighboring chunks.

```sh
go test -run '^$' -bench BenchmarkColdTileEdits -benchmem ./engine_entity_data/engine_entity_data_tilemap
```

One Windows amd64 run on a Ryzen 9 7900X with editor debug tags measured 59 µs and 9,304 allocated bytes per edit within one chunk, and 116 µs and 17,776 bytes across the seam. Both runs held 2,048 occupied cells in 16,384 packed bytes. The benchmark measures temporary CPU allocations separately from retained record storage.
