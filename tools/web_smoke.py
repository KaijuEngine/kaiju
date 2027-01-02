"""Run an editor web export on loopback in Playwright Chromium."""
import argparse
import functools
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import sys
import threading

from playwright.sync_api import sync_playwright


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, help="exported build/web directory")
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--software", action="store_true", help="request SwiftShader for headless CI")
    parser.add_argument("--channel", help="use an installed browser, for example msedge")
    parser.add_argument("--key", help="hold this movement key for 800 ms")
    parser.add_argument("--click", action="append", type=int, nargs=2, metavar=("X", "Y"))
    parser.add_argument("--hold", type=int, nargs=2, metavar=("X", "Y"))
    parser.add_argument("--audio", action="store_true", help="check the WebAudio mixer after a user gesture")
    parser.add_argument("--resize", action="store_true")
    parser.add_argument("--texture-mode", choices=("auto", "fallback"),
                        help="trace block uploads or simulate an adapter without compressed textures")
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    if not (args.folder / "index.html").is_file():
        parser.error("missing index.html in export")

    handler = functools.partial(SimpleHTTPRequestHandler, directory=str(args.folder))
    with ThreadingHTTPServer(("127.0.0.1", 0), handler) as server, sync_playwright() as pw:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        flags = []
        if args.software:
            flags = ["--enable-unsafe-webgpu", "--enable-unsafe-swiftshader", "--use-angle=swiftshader"]
            if sys.platform == "linux":
                # ANGLE and Vulkan need to share WebGPU canvas images.
                flags.extend(["--enable-features=Vulkan", "--use-vulkan=swiftshader"])
        browser = pw.chromium.launch(headless=True, channel=args.channel, args=flags)
        page = browser.new_page(viewport={"width": 960, "height": 540})
        errors = set()
        if args.texture_mode:
            page.add_init_script("""
                window.blockUploads = {};
                const create = GPUDevice.prototype.createTexture;
                GPUDevice.prototype.createTexture = function(desc) {
                    if (/^(bc7|astc)/.test(desc.format)) {
                        blockUploads[desc.format] = (blockUploads[desc.format] || 0) + 1;
                    }
                    return create.call(this, desc);
                };
            """)
            if args.texture_mode == "fallback":
                page.add_init_script("""
                    const has = GPUSupportedFeatures.prototype.has;
                    GPUSupportedFeatures.prototype.has = function(feature) {
                        return !feature.startsWith("texture-compression-") && has.call(this, feature);
                    };
                """)

        def log(msg):
            text = msg.text
            if text in errors:
                return
            if msg.type == "error" or any(tag in text for tag in ('"level":"ERROR"', "level=ERROR", "panic:", "fatal error:", "GPUValidationError", "Uncaptured GPU")):
                errors.add(text)
            if len(errors) < 30:
                print(msg.type, text, flush=True)

        def capture(name):
            page.evaluate('''() => new Promise(done => requestAnimationFrame(() =>
                requestAnimationFrame(() => requestAnimationFrame(() => done()))))''')
            page.wait_for_timeout(500)
            page.screenshot(path=args.output / (name + ".png"))
            print("Captured", name, flush=True)

        page.on("console", log)
        page.on("pageerror", lambda error: errors.add(str(error)))
        page.goto(f"http://127.0.0.1:{server.server_port}/")
        try:
            page.wait_for_function('''() => !/^(Loading |Starting)/.test(document.getElementById("status").textContent)''', timeout=90000)
            if page.locator("#status").text_content():
                raise RuntimeError(page.locator("#status").text_content())
            capture("first")
            if args.texture_mode:
                uploads = page.evaluate("window.blockUploads")
                packs = page.evaluate("""performance.getEntriesByType("resource")
                    .map(r => r.name.match(/[/]textures-(bc7|astc|fallback)[.]/)?.[1]).filter(Boolean)""")
                print("GPU block textures", uploads, "packs", packs)
                if len(set(packs)) > 1:
                    raise RuntimeError("multiple texture packages downloaded")
                if args.texture_mode == "fallback" and (uploads or set(packs) - {"fallback"}):
                    raise RuntimeError("compressed textures used without device support")
            if args.key:
                page.keyboard.down(args.key)
                page.wait_for_timeout(800)
                page.keyboard.up(args.key)
                capture("moved")
            if args.hold:
                page.mouse.move(*args.hold)
                page.mouse.down()
                capture("held")
                page.mouse.up()
            for i, point in enumerate(args.click or []):
                page.mouse.move(*point)
                page.wait_for_timeout(250)
                page.mouse.click(*point, delay=240)
                capture(f"clicked-{i}")
            if args.audio:
                page.wait_for_function("() => window.__kaijuSoloudStatus?.mixes > 0", timeout=5000)
                print("Audio", page.evaluate("window.__kaijuSoloudStatus"))
            if args.resize:
                page.set_viewport_size({"width": 800, "height": 600})
                page.wait_for_function('''() => {const c=document.querySelector("canvas");
                    return c.width === 800 && c.height === 600}''')
                capture("resized")
        finally:
            print("Status:", page.locator("#status").text_content(), flush=True)
            print("Errors:", len(errors), *list(errors)[:5], sep="\n")
            browser.close()
            server.shutdown()
        if errors:
            raise SystemExit(1)


if __name__ == "__main__":
    main()
