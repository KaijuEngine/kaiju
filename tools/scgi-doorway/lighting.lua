local p=kaiju.params()
kaiju.render.configure{stage=true,
    atmosphere={enabled=true,stageSun=true,air=0,haze=0,strength=0,fogDensity=0,shafts=0},
    reflections={enabled=false},skylight={mode="off",screenStrength=0},
    shadows={contact=0,near=6,distance=32,minRadius=4},
    post={enabled=true,autoExposure=false,exposure=p.changed and .7 or 1,toneMap="aces"}}
kaiju.render.save{}
return true
