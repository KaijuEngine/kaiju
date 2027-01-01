"""Run WebGPU device and pixel tests in Playwright Chromium.

Use --hardware to require a non-fallback adapter with BC7 texture support,
--software for SwiftShader or neither for the browser's default adapter.
Requires Go and Playwright.
"""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile


ROOT = Path(__file__).resolve().parents[1]
PAGE = """<!doctype html><html><head><link rel="icon" href="data:,"></head>
<body><p id="status">Starting WebGPU tests</p>
<script src="draws.js"></script>
<script src="wasm_exec.js"></script><script>
(async () => {
    const status = document.getElementById("status");
    const go = new Go();
    window.requireWebGPUHardware = REQUIRE_HARDWARE;
    go.argv = ["webgpu.test", "-test.run=^TestWebGPUFrame$", "-test.v"];
    go.exit = code => {
        // Unlike the game, this test exits while the page is still open.
        // Cancel pending Go runtime wakeups before they resume a dead VM.
        for (const timer of go._scheduledTimeouts?.values() ?? []) clearTimeout(timer);
        go._scheduledTimeouts?.clear();
        status.textContent = code ? "WebGPU tests failed (" + code + ")"
            : !window.webGPUFrameRan ? "WebGPU frame test did not run"
            : window.requireWebGPUHardware && !window.webGPUHardwareRan ? "WebGPU hardware test did not run"
            : "";
    };
    const program = await WebAssembly.instantiateStreaming(fetch("test.wasm"), go.importObject);
    await go.run(program.instance);
})().catch(error => {
    document.getElementById("status").textContent = error.message;
    console.error(error);
});
</script></body></html>
"""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    adapter = parser.add_mutually_exclusive_group()
    adapter.add_argument("--software", action="store_true")
    adapter.add_argument("--hardware", action="store_true")
    parser.add_argument("--channel", help="installed browser channel, e.g. msedge")
    args = parser.parse_args()
    src = ROOT / "src"
    env = dict(os.environ, GOOS="js", GOARCH="wasm", CGO_ENABLED="0")
    goroot = subprocess.check_output(["go", "env", "GOROOT"], env=env, cwd=src, text=True)
    with tempfile.TemporaryDirectory(prefix="kaiju-webgpu-") as tmp:
        folder = Path(tmp)
        loader = (src / "editor/project/web/main.js").read_text(encoding="utf-8")
        (folder / "draws.js").write_text(loader[loader.index("// Kaiju WebGPU command stream v1"):], encoding="utf-8")
        shutil.copyfile(Path(goroot.strip()) / "lib/wasm/wasm_exec.js", folder / "wasm_exec.js")
        page = PAGE.replace("REQUIRE_HARDWARE", "true" if args.hardware else "false")
        (folder / "index.html").write_text(page, encoding="utf-8")
        subprocess.run(["go", "test", "-mod=readonly", "-c", "-o", folder / "test.wasm",
                        "./rendering"], cwd=src, env=env, check=True)
        smoke = [sys.executable, ROOT / "tools/web_smoke.py", folder, "--output", folder]
        if args.software:
            smoke.append("--software")
        if args.channel:
            smoke.extend(["--channel", args.channel])
        subprocess.run(smoke, check=True)


if __name__ == "__main__":
    main()
