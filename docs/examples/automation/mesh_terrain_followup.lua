-- Continue the Foothills terrain after an artist edits the river course.
-- Default: inspect the saved source and evaluate a private depth change.
-- For the active editor document, pass {live=true}. To commit, rerun with
-- the same depth, the returned sourceRevision as expectedRevision and
-- step="preview" (live proposal), step="apply" (live undo step) or
-- step="save" (saved source). Publishing is separate.
local p = kaiju.params()
local t = kaiju.terrain
local step = p.step or "check"
local path = p.path or "database/terrain/Foothills.terrain.json"
local layerName = p.layer or "Glacial river"
local channel = p.channel or "river"
local depth = p.depth or 0.48
assert(type(depth) == "number" and depth > 0, "Choose a positive river depth")
assert(step == "check" or (p.live and (step == "preview" or step == "apply")) or
       (not p.live and step == "save"), "Use preview or apply for live work or save for a saved source")

local source
if p.live then
    assert(not t.view().trial, "Review the existing proposal first")
    source = t.current()
    assert(not p.path or source.path == p.path, "A different terrain is open")
else
    source = t.open{path=path}
end
if step ~= "check" or p.expectedRevision then
    assert(source.revision == p.expectedRevision,
           "Review the latest terrain and pass sourceRevision as expectedRevision")
end

-- A layer can move or become nested. A second match is a reason to stop.
local layer
for _, candidate in ipairs(source.layers) do
    if candidate.name == layerName then
        assert(not layer, "Duplicate river layer name")
        layer = candidate
    end
end
assert(layer, "River layer missing or renamed")
assert(not layer.effectiveLocked and not layer.effectiveHidden,
       "The river layer or a parent is locked or hidden")

-- The river layer also contains bank and shoreline splines. Match the bed
-- by its painted channel and optionally a specific label.
local index, bed
for i, op in ipairs(layer.operations) do
    if op.tool == "spline" and op.channel == channel and
       (not p.label or op.label == p.label) then
        assert(not bed, "Ambiguous river bed. Supply a unique operation label.")
        index, bed = i, op
    end
end
assert(bed and not bed.hidden and (bed.value or 0) > 0, "Expected a visible carving spline")

-- Update only Target. Keep control points, bank widths, masks and all
-- subsequent paint and foliage work. Restore the artist's layer selection.
local update = {op="update", value=depth}
if bed.label and bed.label ~= "" then
    update.targetLabel = bed.label
else
    -- Older sources may have no labels. The match above must be unique.
    update.index = index
end
local result = t.patch{revision=source.revision, edits={
    {op="select", name=layerName},
    update,
    {op="select", index=source.active}
}}
local after = t.inspect()
local changed = after.layers[layer.index].operations[index]
assert(math.abs(changed.value-depth) < 0.00001 and #changed.points == #bed.points)
for i, point in ipairs(bed.points) do
    for axis=1,3 do
        assert(changed.points[i][axis] == point[axis], "River course changed")
    end
end
assert(after.layerCount == source.layerCount and after.active == source.active)
if step == "preview" then
    t.preview{revision=result.revision}
elseif step == "apply" then
    t.apply{revision=result.revision}
elseif step == "save" then
    t.save{revision=result.revision}
end
return {
    step=step, id=source.id, path=source.path, sourceRevision=source.revision,
    resultRevision=result.revision, layer=layerName, operation=index, label=bed.label, channel=channel,
    originalDepth=bed.value, proposedDepth=changed.value, points=#changed.points,
    beforePlants=source.placements, afterPlants=after.placements,
    beforeTriangles=source.triangles, afterTriangles=after.triangles
}
