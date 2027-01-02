-- Preview a stationary late-afternoon sun. The stage must have a directional light.
local p = kaiju.render.configure{
    stage=true,
    shadows={overrideSun=true, azimuth=45, elevation=50},
    atmosphere={
        enabled=true, clock=true, hour=16, daySeconds=0,
        air=1, haze=1.2, strength=1,
        fogDensity=.002, fogStart=3, fogHeight=0, fogFalloff=.03,
        fogColor={.34,.43,.54}, shafts=.5, samples=8,
        volumes={{center={0,1,0}, radius=6, color={.42,.53,.60}, density=.02}},
    },
    reflections={
        enabled=true, intensity=1, rotation=0, normalFilter=.6, foliage=.45,
    },
    post={
        enabled=true, autoExposure=false, exposure=1, toneMap="neutral",
        bloom=.12, threshold=1.2, tint={1,.97,.94}, vignette=.14,
        contrast=1.03, saturation=1, lutStrength=1,
        volumes={{center={0,2,4}, radius=4, exposure=1.2, saturation=.95, tint={1,1,1}}},
    },
}
return p
