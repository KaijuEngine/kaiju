-- Draft only. Capture studio to review before saving.
local m = kaiju.material
m.create{preset="camera-echo", name="Depth Echo"}
m.patch{edits={{op="set", id="feedback", value=.63}}}
assert(m.validate{}.valid)
assert(m.compile{}.stages.compute)
assert(m.profile{}.history)
m.preview{}
