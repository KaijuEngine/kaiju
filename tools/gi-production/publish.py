"""Run compact transport through the dedicated Gallery shader on original triangles.

Build a separate diagnostic game using the already cooked dedicated materials.
The runtime owns the texture. No captured or reference light enters this build.
"""
import argparse
from pathlib import Path
import shutil
import subprocess

from filtered import CACHE, ROOT, change


def stream_updates(rendering, gpu, frame):
    # The packer owns its pixels until the next solve. This one-view path
    # drains all writes before returning from readyFrameImpl. Ordinary queued
    # writes must still take a private copy of mutable caller data.
    ring = rendering / "gpu_image_write_ring_vulkan.go"
    signature = "func (g *GPUDevice) queueTextureWritePixels(texture *Texture, requests []GPUImageWriteRequest) error {"
    change(ring, signature, signature + """
        return g.queueFramePixels(texture, requests, false)
    }
    func (g *GPUDevice) queueFramePixels(texture *Texture, requests []GPUImageWriteRequest, borrowed bool) error {""")
    change(ring, "slab := make([]byte, totalBytes)", "if !borrowed { slab := make([]byte, totalBytes)")
    change(ring, "slab = slab[n:]", "slab = slab[n:] }")
    change(ring, "neededCap := defaultImageWriteRingBytes", """neededCap := defaultImageWriteRingBytes
        if len(g.pendingImageWrites)==1 && g.pendingImageWrites[0].borrowed {
            neededCap = 64*1024
        }""")
    change(ring, "type pendingImageWrite struct {", "type pendingImageWrite struct {\n borrowed bool")
    change(ring, "requests: cloned,", "requests: cloned, borrowed:borrowed,")
    change(gpu, "g.queueTextureWritePixels(t, []GPUImageWriteRequest{patch})",
           "g.queueFramePixels(t, []GPUImageWriteRequest{patch}, true)")
    # A new image revision never changes the corner addresses.
    change(gpu, "if slot.revision != s.revision {",
           "if slot.revision == 0 || (s.layout == nil && slot.revision != s.revision) {")
    change(frame, "g.recordPendingImageWrites(frame)", """g.recordPendingImageWrites(frame)
    for _, view := range views {
        if view.Options.surfaceGI.ProbeMode != 2 {continue}
        if v := view.Key(); v != nil {
            v.mutex.Lock()
            for i := range g.imageWriteRing {
                v.surfaceStats.GPUBytes += int(g.imageWriteRing[i].capacity)
            }
            v.mutex.Unlock()
        }
    }""")
    subprocess.run(["gofmt", "-w", ring], check=True)


def overlap_solve(gpu, frame):
    # Only the private, immutable-geometry CPU field may be touched by the
    # worker. GPU setup and the final light selection stay on the render thread.
    change(gpu, "layout *publishedAtlas", "layout *publishedAtlas\n    unpublished bool")
    change(gpu.with_name("surface_gi.go"), "type SurfaceGIStats struct {", """type SurfaceGIStats struct {
        EarlySolves, Recomputed int""")
    change(gpu, "values, changed, err := s.field.Update(points[:count])", """values, changed, err := s.field.Update(points[:count])
    if s.unpublished && changed {s.stats.Recomputed++}
    changed = changed || s.unpublished""")
    change(gpu, "s.revision++", "s.unpublished = false\n        s.revision++")
    change(gpu, "func (g *GPUDevice) prepareSurfaceGI(", """// overlapIncident starts only after the initial view and its field are
// resident. A skipped or out-of-date frame keeps its pending publication.
func (g *GPUDevice) overlapIncident(views []RenderViewFrame, lights LightsForRender) <-chan struct{} {
    for _, view := range views {
        settings := view.Options.surfaceGI
        if settings.Mode != SurfaceGILive || settings.ProbeMode != 2 || view.Options.UIIsolation {continue}
        state := g.globalUniformsForView(view.Key())
        if state == nil || state.surface == nil {continue}
        s := state.surface
        if s.settings != settings || s.scene != view.surface || !s.ready || s.failure != nil || s.layout == nil {continue}
        // One active point light, no competing camera-dependent selection.
        if view.Options.clusteredLighting() {continue}
        local := view.Options.localLights(lights)
        var source incident.Point
        count:=0
        for i:=range local.Lights {
            l:=&local.Lights[i]
            if !l.IsValid() || l.lightType != LightTypePoint || l.intensity <= 0 {continue}
            source=incident.Point{Position:l.position, Radiance:l.diffuse.Scale(matrix.Float(l.intensity)),
                Constant:matrix.Float(l.constant),Linear:matrix.Float(l.linear),Quadratic:matrix.Float(l.quadratic)}
            count++
        }
        if count != 1 {continue}
        done:=make(chan struct{})
        go func(){
            defer close(done)
            _, changed, err:=s.field.Update([]incident.Point{source})
            if err==nil && changed {s.unpublished=true; s.stats.EarlySolves++}
        }()
        return done
    }
    return nil
}

func (g *GPUDevice) prepareSurfaceGI(""")
    change(frame, "cpu := RenderCPUTiming{Between: t.checkpoint()}", """cpu := RenderCPUTiming{Between: t.checkpoint()}
    pending := g.overlapIncident(views, lights)
    if pending!=nil {defer func(){if pending!=nil {<-pending}}()}""")
    change(frame, "painter.combinedTargets.beginFrame(g)", """painter.combinedTargets.beginFrame(g)
    if pending!=nil {<-pending; pending=nil}""")


def prepare(game, variant="dedicated", stream=False, overlap=False, inline=None):
    source = CACHE / f"gi-{variant}-game"
    game.mkdir()
    for name in ("kaiju", "src"):
        shutil.copytree(source / name, game / name)
    shutil.copyfile(source / "go.work", game / "go.work")
    (game / "build").mkdir()
    shutil.copyfile(source / "build/game.dat", game / "build/game.dat")
    rendering = game / "kaiju/rendering"
    for file in (ROOT / "src/rendering/gi/incident").glob("*.go"):
        if not file.name.endswith("_test.go"):
            shutil.copyfile(file, rendering / "gi/incident" / file.name)
    surface = game / "src/gameplay/surface.go"
    for name in ("session_android.go", "pixels_android.go"):
        shutil.copyfile(ROOT / "tools/gi-production/gameplay" / name, surface.with_name(name))
    # This executable has no static texture mode. Preserve the distinct
    # request and statistics label all the way through the launch.
    text = surface.read_text(encoding="utf8")
    if text.count('"filtered"') != 3:
        raise ValueError("Unexpected dedicated receiver")
    surface.write_text(text.replace('"filtered"', '"published"'), encoding="utf8")
    change(surface, '_ "embed"', '')
    change(surface, '//go:embed lookup.rgba\nvar samples []byte', '')
    change(surface, '''data := samples
			if Mode == "shared" {
				data = make([]byte, len(samples))
			}''', 'data := make([]byte, 256*256*4)')
    change(surface, "s.ProbeMap = probe", """s.ProbeMap = probe
        if Mode == "shared" { s.Mode = rendering.SurfaceGILive }
        if Mode != "live" { s.Directions = 168 }
    """)
    # The isolated display probe uses a one-interval mesh only for addressing.
    # Maintain the larger field separately so gl_VertexIndex stays unchanged.
    gpu = rendering / "surface_gi_vulkan.go"
    change(gpu, "type surfaceGPU struct {", """type surfaceGPU struct {
        layout *publishedAtlas
    """)
    change(gpu, "if s.settings.Adaptive {\n\t\tfield, err =", """if s.settings.ProbeMode == 2 {
        s.layout, err = newPublishedAtlas(faces)
        if err != nil { return err }
        field, err = incident.NewCompactLevels(faces, s.layout.levels, s.settings.Directions, sample, .35, true)
        if err == nil {
            s.stats.Donors = field.Donors()
            s.stats.CPUBytes += len(s.layout.pixels) + len(s.layout.levels) + len(s.layout.scatter)*4
        }
    } else if s.settings.Adaptive {
        field, err =""")
    # Before the first Stage update there can be geometry but no lights.
    # Install mapping and the zero texture immediately. Freeze lookup only
    # after a real light has been evaluated. Later zero-light frames still
    # invalidate shared illumination in the normal update.
    change(gpu, "if s.revision != 0 && s.settings.Mode == SurfaceGILookup {",
           "if s.stats.Updates != 0 && s.settings.Mode == SurfaceGILookup {")
    change(gpu, "s.stats.Updates++", """if s.layout == nil || count > 0 || s.stats.Updates != 0 {
        s.stats.Updates++
    }""")
    change(gpu, "s.atlas.update(values)", """if s.layout != nil {
            if err := s.layout.pack(values); err != nil { return err }
        } else { s.atlas.update(values) }""")
    change(gpu, "if s.settings.ProbeMode != 0 {", "if s.settings.ProbeMode != 0 && s.revision == 0 {")
    change(gpu, "if err := s.update(lights, view.Options.clusteredLighting());", """previous := s.revision
    if err := s.update(lights, view.Options.clusteredLighting());""")
    change(gpu, "slot := &s.slots[g.Painter.currentFrame]", """if s.layout != nil {
        stats.Sites = len(s.layout.scatter)
        if previous != s.revision && s.stats.Updates > 0 {
            t := s.settings.ProbeMap
            if !textureDescriptorReady(t) {panic("publication without a resident image")}
            patch := GPUImageWriteRequest{Region: matrix.Vec4i{0,0,256,int32(len(s.layout.pixels)/1024)}, Pixels:s.layout.pixels}
            if err := g.queueTextureWritePixels(t, []GPUImageWriteRequest{patch}); err != nil {panic(err)}
            stats.UploadedBytes += len(patch.Pixels)
        }
        stats.GPUBytes += 256*256*4
    }
    slot := &s.slots[g.Painter.currentFrame]""")
    # Run after frame acquisition and light selection but before this frame's
    # transfer recorder. A write queued during DrawView would arrive too late.
    frame = rendering / "gpu_device_vulkan.go"
    change(frame, "g.recordPendingImageWrites(frame)", """for _, view := range views {
        if view.Options.surfaceGI.ProbeMode != 2 {continue}
        if state := g.globalUniformsForView(view.Key()); state != nil {
            selected := lights
            selected.Lights = state.lights.values[:state.lights.count]
            g.prepareSurfaceGI(state, view, selected)
        }
    }
    g.recordPendingImageWrites(frame)""")
    draw = rendering / "drawing.go"
    change(draw, "if state.surface != nil || view.Options.surfaceGI.Mode != SurfaceGIOff {",
           "if view.Options.surfaceGI.ProbeMode != 2 && (state.surface != nil || view.Options.surfaceGI.Mode != SurfaceGIOff) {")
    publish = rendering / "published_atlas.go"
    shutil.copyfile(Path(__file__).with_name("testdata") / "published_atlas.go.txt", publish)
    test = rendering / "published_atlas_test.go"
    shutil.copyfile(Path(__file__).with_name("testdata") / "published_atlas_test.go.txt", test)
    if stream:
        stream_updates(rendering, gpu, frame)
    if overlap:
        overlap_solve(gpu, frame)
    if variant == "point2":
        from point import prepare_runtime
        prepare_runtime(rendering, surface, frame, change)
    if inline is not None:
        from verify.parity.specialize import specialize_game
        if inline:
            specialize_game(game, expected_digest=inline)
        else:
            specialize_game(game)
    subprocess.run(["gofmt", "-w", surface, gpu, frame, draw, publish, test], check=True)
    subprocess.run(["go", "test", "-count=1", "-run", "^Test(PublishedAtlas|PointShadow.*)$", "./rendering"],
                   cwd=game/"kaiju", check=True)
    subprocess.run(["go", "build", "-tags=surfacegi", "-o", "../build/game.exe", "./"], cwd=game/"src", check=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    variant = parser.add_mutually_exclusive_group()
    variant.add_argument("--late", action="store_const", const="late", dest="variant", help="Use the late environment shader cook")
    variant.add_argument("--relaxed", action="store_const", const="relaxed", dest="variant", help="Use relaxed GI response precision")
    parser.add_argument("--stream", action="store_true", help="Stage the single-view atlas directly and charge all transfer rings")
    parser.add_argument("--overlap", action="store_true", help="Test one lamp solve during acquisition")
    parser.add_argument("--inline", nargs="?", const="", metavar="ARCHIVE_SHA256",
                        help="Check and specialize uniform material inputs of a relaxed cook")
    variant.add_argument("--point", action="store_const", const="point2", dest="variant",
                         help="Compare one point shadow on both off and shared Studio variants")
    args = parser.parse_args()
    if args.variant == "point2" and not args.stream:
        parser.error("The isolated point shadow requires --stream")
    if args.inline is not None and args.variant != "relaxed":
        parser.error("Verified inline material inputs require --relaxed")
    prepare(args.output.resolve(), args.variant or "dedicated", args.stream, args.overlap, args.inline)
