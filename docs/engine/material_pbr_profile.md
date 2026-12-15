# Profiling generated PBR

Rebuild graph assets to pick up lighting compiler changes. The runtime
uploads the first four luminous light slots once per legacy view. Generated
PBR reads those bits from the same global mask used for clustered lighting.
This removes the light search at every vertex and the four interpolated
light IDs. The mask preserves slot order, holes, ambient-only lights and
the Studio sky key. Native shaders keep their own instance light IDs.

## Shadow quality

For opaque PBR, enable `materialbuild.Options.ReceiverPlane` to match the
native `pbr_opaque` variant. This corrects depth at each shadow filter tap
on a sloping receiver and enables early depth tests and unblended output.
It adds work for directional shadows. The default path keeps the regular
PBR filter. Masked and transparent surfaces reject the option.

From `src`, with `glslc` on PATH, build a material with this option.

```powershell
$env:CGO_ENABLED = '0'
go run ./tools/materialc -id stone -receiver-plane -out stone.material stock-pbr
```

## Measure the opaque pass

Use a Vulkan machine with GPU timestamps. Build the editor from `src`, then
run the two tests in the repository root with the same display settings.

```powershell
$env:CGO_ENABLED = '0'
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
.\kaijuengine.com.exe -integrationtest=material-lighting
.\kaijuengine.com.exe -integrationtest=material-pbr-profile
```

* `material-lighting` draws a wall under one directional light in legacy
  mode. Compare step 0 (native) with step 1 (compiled). Step 2 removes a
  shadow caster by changing its opacity and is a correctness check only.
* `material-pbr-profile` draws 60 overlapping spheres with varying metallic
  and roughness values under a shadowed sun and six clustered point lights.
  A fixed caster keeps the shadow map stable. Each quality level runs in
  native, compiled, compiled, native order to reduce clock drift. Each
  block warms up for 24 frames and records 60 GPU samples. The report
  includes the median and 95th percentile of the 120 samples per path.
  The image check rejects a blank reference and a root mean square error
  above one code value across the captured RGBA8 channels.

The reported ratio divides the generated median by the native median.
For a dedicated regression machine, set `KAIJU_PBR_MAX_RATIO=1.03` to
fail if either quality level exceeds 103% of its corresponding native
time. By default, the test reports performance without a timing threshold.
Repeat the run on an idle GPU and check for outliers before attributing a
slowdown to shader code. Timings cover the entire opaque pass, including
fixed scene costs, at the reported resolution.
