-- Try a painted reflective band with a gameplay-driven color change.
-- The preview is temporary. This script does not write project files.
local m = kaiju.material
m.create{preset="toon-glass", name="Enchanted Glass"}
m.generate{seed=29, ranges={opacity={0.48,0.66}}}
m.response{lighting={
    layer="layer.highlight", axis="highlight", stops={
        {position=0, width=0, color={0,0,0}, mode="step"},
        {position=0.82, width=0.11, color={0.65,1,0.95}, mode="smooth"}
    }
}}
m.paint{mask={layer="layer.highlight", strokes={
    {points={{0.18,0.36},{0.27,0.53},{0.38,0.62}},
     radius=0.14, hardness=0.55, strength=1, spacing=0.25}
}}}
local source = m.response{preset="charge"}
local sample = m.audition{input="charge", value=0.8}
assert(m.inspect().revision == source.revision)
assert(m.validate().valid)
local profile = m.profile{profile="Mobile"}
m.preview{mesh="bottle", revision=source.revision}
return {revision=source.revision, sample=sample.parameters,
        instructions=profile.instructions, samples=profile.textureSamples}
