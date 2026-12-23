"use strict";

async function download(name) {
    const response = await fetch(name);
    if (!response.ok) throw new Error(name + " (HTTP " + response.status + ")");
    // Static hosts can serve the gzip file directly or apply Content-Encoding.
    if (response.headers.get("Content-Encoding") === "gzip") return response.body;
    return response.body.pipeThrough(new DecompressionStream("gzip"));
}

async function startGame() {
    const status = document.getElementById("status");
    if (!window.isSecureContext || location.protocol === "file:") {
        throw new Error("Serve this game over HTTPS or http://localhost to use WebGPU.");
    }
    if (!navigator.gpu) throw new Error("WebGPU is unavailable in this browser.");
    const go = new Go();
    const [program, data] = await Promise.all([
        download("game.wasm.gz").then(stream => WebAssembly.instantiateStreaming(
            new Response(stream, { headers: { "Content-Type": "application/wasm" } }), go.importObject)),
        download("game.dat.gz").then(stream => new Response(stream).arrayBuffer())
    ]);
    globalThis.kaijuArchives = { "game.dat": new Uint8Array(data) };
    const canvas = document.getElementById("kaiju");
    canvas.focus();
    status.textContent = "Starting…";
    window.addEventListener("kaiju-ready", () => { status.textContent = ""; }, { once: true });
    const exit = go.exit;
    go.exit = code => {
        exit(code);
        if (code) status.textContent = "Game exited with code " + code + ". See the browser console for details.";
    };
    await go.run(program.instance);
}

startGame().catch(error => {
    document.getElementById("status").textContent = error.message;
    console.error(error);
});
