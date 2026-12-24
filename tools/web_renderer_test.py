"""Run WebGPU device and pixel tests in Playwright Chromium.

Run python tools/web_renderer_test.py --software for SwiftShader, or omit
--software to test the browser's default adapter. Requires Go and Playwright.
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
<script src="wasm_exec.js"></script><script>
(async () => {
    const status = document.getElementById("status");
    const go = new Go();
    go.argv = ["webgpu.test", "-test.run=^TestWebGPUFrame$", "-test.v"];
    go.exit = code => {
        status.textContent = code ? "WebGPU tests failed (" + code + ")"
            : window.webGPUFrameRan ? "" : "WebGPU frame test did not run";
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
    parser.add_argument("--software", action="store_true")
    parser.add_argument("--channel", help="installed browser channel, e.g. msedge")
    args = parser.parse_args()
    src = ROOT / "src"
    env = dict(os.environ, GOOS="js", GOARCH="wasm", CGO_ENABLED="0")
    goroot = subprocess.check_output(["go", "env", "GOROOT"], env=env, cwd=src, text=True)
    with tempfile.TemporaryDirectory(prefix="kaiju-webgpu-") as tmp:
        folder = Path(tmp)
        shutil.copyfile(Path(goroot.strip()) / "lib/wasm/wasm_exec.js", folder / "wasm_exec.js")
        (folder / "index.html").write_text(PAGE, encoding="utf-8")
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
