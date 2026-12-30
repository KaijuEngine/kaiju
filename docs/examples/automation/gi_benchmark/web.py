"""Measure the exported GI route in a hardware WebGPU browser on loopback."""
import argparse
import functools
import json
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import threading
import time

from playwright.sync_api import sync_playwright


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, help="Web export of the GI route")
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--channel", default="msedge")
    parser.add_argument("--adapter-luid", help="Windows adapter LUID as decimal HighPart,LowPart")
    parser.add_argument("--width", type=int, default=1280)
    parser.add_argument("--height", type=int, default=720)
    parser.add_argument("--timeout", type=int, default=240)
    parser.add_argument("--sustain", action="store_true", help="measure 5,400 consecutive frames on Auto")
    args = parser.parse_args()
    if not (args.folder / "index.html").is_file():
        parser.error("missing index.html in export")
    args.output.mkdir(parents=True, exist_ok=True)
    handler = functools.partial(SimpleHTTPRequestHandler, directory=str(args.folder))
    with ThreadingHTTPServer(("127.0.0.1", 0), handler) as server, sync_playwright() as pw:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        flags = ["--use-adapter-luid=" + args.adapter_luid] if args.adapter_luid else []
        browser = pw.chromium.launch(headless=True, channel=args.channel, args=flags)
        page = browser.new_page(viewport={"width": args.width, "height": args.height})
        errors = []
        results = []
        # Record the actual adapter returned to the game, including fallback status.
        page.add_init_script("""
            const request = GPU.prototype.requestAdapter;
            GPU.prototype.requestAdapter = async function(opts) {
                const a = await request.call(this, opts);
                if (a) {
                    const info = a.info;
                    window.giAdapter = {vendor:info.vendor, architecture:info.architecture,
                        device:info.device, description:info.description, fallback:info.isFallbackAdapter};
                }
                return a;
            };
        """)

        def console(msg):
            text = msg.text
            if text.startswith(("GI progress.json ", "GI report.json ")):
                _, name, raw = text.split(" ", 2)
                report = json.loads(raw)
                if report["Runs"]:
                    run = report["Runs"][-1]
                    print(run["Mode"], run["Iteration"], round(run["FPS"], 2),
                          run["WallMS"], run["WallOver25MS"], flush=True)
                if name == "report.json":
                    results.append(report)
            else:
                print(msg.type, text[:480], flush=True)
                if msg.type == "error" or "level=ERROR" in text:
                    errors.append(text)

        page.on("console", console)
        page.on("pageerror", lambda error: errors.append(str(error)))
        try:
            query = "?sustain" if args.sustain else ""
            page.goto(f"http://127.0.0.1:{server.server_port}/{query}")
            deadline = time.monotonic() + args.timeout
            while not results and not errors and time.monotonic() < deadline:
                page.wait_for_timeout(250)
            adapter = page.evaluate("window.giAdapter")
            print("Adapter", adapter, flush=True)
            page.screenshot(path=args.output / "route.png")
            if errors or not results:
                raise RuntimeError(errors[:3] or "GI route timed out")
            report = results[0]
            report.update(Browser=browser.version, WebAdapter=adapter)
            print("Extent", report["Extent"], "raster", report["Raster"])
            (args.output / "report.json").write_text(json.dumps(report, indent=2), encoding="utf-8")
            if report["Error"]:
                raise RuntimeError(report["Error"])
            if args.sustain and (report["Frames"] != 5400 or report["Runs"][0]["Mode"] != "auto"):
                raise RuntimeError("Export does not include the sustained route")
            if not adapter or adapter["fallback"]:
                raise RuntimeError("A hardware adapter is required for performance results")
        finally:
            browser.close()
            server.shutdown()


if __name__ == "__main__":
    main()
