"""Overlay a diagnostic on the preserved player revision without changing its SDK."""
import argparse
import json
from pathlib import Path

from kaiju_cache import CACHE_ROOT

ROOT = Path(__file__).resolve().parents[2]


def overlay(scene):
    project = CACHE_ROOT/f"gi-transfer-window-{scene}"
    sdk = project/"kaiju/rendering"
    out = project/"build/window"
    out.mkdir(exist_ok=True)
    mapping = {}

    def inject(file, anchor, replacement):
        path = sdk/file
        source = path.read_text(encoding="utf8")
        if source.count(anchor) != 1:
            raise ValueError(f"Review {file} before using this SDK")
        target = out/file
        target.write_text(source.replace(anchor, replacement), encoding="utf8")
        mapping[str(path)] = str(target)

    for name in ("window_barrier.go", "window_survey.go", "window_packet.go"):
        path = Path("gi/firsthit")/name
        mapping[str(sdk/path)] = str(ROOT/"src/rendering"/path)
    marker = "type surfaceTransfer struct {"
    inject("surface_transfer_vulkan.go", marker, """var windowSurveyOption string

type surfaceTransfer struct {
    survey *firsthit.WindowSurvey""")
    marker = """faces, materials, err := s.scene.firstHitInputs(meshes)
		if err != nil {
			return err
		}"""
    inject("surface_piece_vulkan.go", marker, marker+"""
        if windowSurveyOption == "1" {
            t.survey, err = firsthit.SurveyWindows(faces, queries, basis)
            if err != nil { return err }
        }""")
    marker = "s.failure = s.updateTransfer(g,"
    inject("surface_gi_vulkan.go", marker, """if probe:=s.transfer.survey; probe!=nil {
                frame:=(*GlobalShaderData)(state.mapped[g.Painter.currentFrame])
                probe.Measure(frame.View, frame.Projection, frame.CameraPosition, src.values[:src.count])
            }
            """+marker)
    result = out/"overlay.json"
    result.write_text(json.dumps({"Replace": mapping}), encoding="utf8")
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("scene", choices=("nocturne", "gallery"))
    print(overlay(parser.parse_args().scene))
