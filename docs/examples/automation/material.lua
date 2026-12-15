-- Preview a potion bottle finish. The editor and headless sessions share this graph.
local m = kaiju.material
local glass = m.create{preset="toon-glass", name="Sea Glass"}
local edit = m.patch{
    revision=glass.revision,
    edits={
        {op="set", id="tint", value={0.04, 0.72, 0.63}},
        {op="set", id="opacity", value=0.58},
        {op="set", id="layer.highlight.width", value=0.22}
    }
}
local check = m.validate()
assert(check.valid, "Check material.validate diagnostics")
local profile = m.profile()
m.preview{mesh="sphere"}
return {revision=edit.revision, instructions=profile.instructions, samples=profile.textureSamples}
