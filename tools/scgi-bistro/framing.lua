-- Fixed work lights illuminate the material and shadow changes in the test.
-- They are separate from the emissive lanterns and the switched blue lamp.
local p=kaiju.params()
local s=kaiju.stage.current()
local function key(name,position,power,color)
    s:create("light",{name=name,position=position,fields={
        Type=1,Intensity=power,Constant=1,Linear=.1,Quadratic=1,
        Ambient={0,0,0},Diffuse=color,Specular=color,CastsShadows=true}})
end
key("Pavement light",{-3.39,1.78,.15},16,{.84,.92,1})
key("Dining light",{2.39,2.48,-2.35},13,{1,.76,.53})
local cam=s:get("Guided tour")
local d=cam:describe().components["bistro-tour"]
if p.scene=="Exterior" then
    d.endLook={-1.2,.69,-.77}
else
    d.endLook={.62,.50,-1.09}
end
cam.components={["bistro-tour"]=d}
s:save()
return cam:describe().components["bistro-tour"]
