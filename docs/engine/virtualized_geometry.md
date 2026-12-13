# Virtualized Geometry

Kaiju automatically prepares eligible static mesh assets during import and selects detail independently for each placement and viewport. This replaces the old whole-mesh auto-LOD generator and the `showlods` console command.

## Editor workflow

1. Open **Settings → Project → Virtualized Geometry**. Close Settings to apply the changes.
2. In **Content**, open **Folder settings** to set the default for a folder and its subfolders, or select a mesh to override it for every placement of that asset. **Inherit** uses the nearest folder override, then the project policy. **Enabled** bypasses the project switch and size threshold for supported sections. **Disabled** uses the source triangles. Folder choices are saved in the existing `.kaiju.json` under `defaults.virtualizedGeometry`. Choosing **Inherit** removes that field.
3. Open **Virtualized Geometry** in the upper right of a Stage pane. Choose **Clusters** and **Show statistics**. Move the camera and watch the submitted triangle count. Use **Freeze selection** to inspect the current detail from another angle and **Resume selection** to follow the camera again.
4. Compare **Shaded** with **Original** to judge the result at the target viewing distance. Each split pane has separate controls.

| Project setting | Default | Effect |
| --- | --- | --- |
| Enabled by default | On | Automatically cook eligible assets that inherit project settings. |
| Minimum triangles | 8,192 | Count eligible triangles across the asset. |
| Target screen error | 1 px | Lower values request finer detail. This is a selection threshold. A cold cache or tight budget can leave a coarser surface visible. |
| Geometry memory budget | 128 MiB | Shared pool for streamed GPU detail across views, up to 1,024 MiB. |
| Upload budget per frame | 2 MiB | Caps detail uploaded across all views per frame, up to the pool size. |

Changing the default switch, size threshold, folder setting or asset override rebuilds affected products synchronously. Large projects may pause while this runs. Error and budget changes apply without recooking. A smaller pool can flush existing detail.

### Stage views

| Mode | What to look for |
| --- | --- |
| Shaded | Regular material and selected geometry. |
| Clusters | Individual triangle patches in distinct colors. |
| Groups | Patches that participate in the same refinement and share a page. |
| Detail | Red marks the finest level. Coarser levels shift toward blue. |
| Error | Green to red shows projected error, saturating at four times the target. |
| Residency | Orange indicates detail above the error target. Green indicates the target is met. |
| Culling | Green indicates groups intersecting the selection frustum. Freeze selection and move the camera to see rejected roots in red. Whole-object culling still applies. |
| Original | Full source topology with the original material. This may allocate an extra full-resolution GPU mesh. |

Statistics count Virtualized Geometry draws in the view. Page totals include pinned roots. The memory budget excludes roots, hierarchy metadata, command buffers, source data and any full-resolution comparison buffers.

## Implementation and limits

The Go cooker in `src/rendering/virtual_geometry` partitions each section into clusters of up to 128 triangles and 128 vertices, then groups up to 16 clusters per page. It simplifies each group while protecting boundary vertices, split attributes and shared material borders. A finer group can replace multiple coarse patches only when all parents participate and its page is resident. Missing detail leaves the coarser surface visible.

The CPU evaluates screen error, culling and page requests. Supported Vulkan devices also resolve shared refinements and emit indexed indirect commands through `virtual_geometry.comp`. Direct indexed draws handle unsupported devices, command-buffer overflow, shared instanced cuts, shadow passes and diagnostics. The renderer uses the existing material and vertex layout.

- **Eligible assets** include opaque static triangle sections imported through the GLB, glTF, OBJ and FBX pipelines. Animated, skinned, morph-target, masked and blended sections keep their original geometry. Enabling an asset preserves these exclusions. There is no special foliage or skeletal cooker.
- **Editor and debug builds** retain the source geometry and cooked hierarchy in the mesh product. The editor uses source geometry for snapping and picking data.
- **Packaged stages** open metadata and coarse roots first. Desktop archives read individual checksummed group pages asynchronously from disk. Android retains its existing in-memory archive backing. A failed detail read leaves that region coarse. The package retains the original mesh product for fallback, increasing disk space and peak packaging memory.
- **Programmatic meshes** can use `virtual_geometry.Build` and `MeshCache.MeshWithGeometry`. Pass a map of shared positions to the cooker when preparing adjacent sections. Ordinary `MeshCache.Mesh` calls keep the supplied topology. Updating vertices through `MeshCache.UpdateMeshVertices` switches a virtualized mesh back to the source topology.

## Verification

Run from the repository root in PowerShell. The optional GPU verification flag requires a Vulkan device supporting the indirect path. It compares generated commands with the CPU result after the frame fence.

```powershell
$env:CGO_ENABLED = "0"
Set-Location src
go test ./...
go test -tags="debug,editor,filedrop,rawsrc" ./...
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
$env:KAIJU_VERIFY_GEOMETRY = "1"
.\kaijuengine.com.exe -integrationtest=virtualized-geometry
.\kaijuengine.com.exe -integrationtest=stage-virtualized-geometry
.\kaijuengine.com.exe -integrationtest=virtualized-geometry-settings
```

The first test cooks the two-section Adventure arch with 2,097,152 triangles. It captures each view, compares coverage and color with the original, then forces page eviction. The Stage test exercises the viewport menu, statistics, freeze and split views. The settings test changes project and asset policies through the editor and checks the rebuilt mesh.
