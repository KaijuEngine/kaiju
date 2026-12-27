"use strict";

const loader = document.getElementById("loader");
const message = document.getElementById("status");
const progress = loader.querySelector("progress");
const percent = document.getElementById("percent");
const controller = new AbortController();

function showError(error) {
    controller.abort();
    progress.remove();
    percent.remove();
    message.textContent = error.message;
    loader.hidden = false;
    console.error(error);
}

globalThis.kaijuWebDeviceLost = info => {
    if (info.reason === "destroyed") return;
    console.error("WebGPU device lost", info.message);
    document.exitPointerLock?.();
    showError(new Error("The browser lost its graphics device. Reload the page to restart."));
};

async function download(name, advance) {
    const response = await fetch(name, { signal: controller.signal });
    if (!response.ok) throw new Error(name + " (HTTP " + response.status + ")");
    // Static hosts can serve the gzip file directly or apply Content-Encoding.
    const decoded = response.headers.get("Content-Encoding") === "gzip"
        ? response.body : response.body.pipeThrough(new DecompressionStream("gzip"));
    return decoded.pipeThrough(new TransformStream({
        transform(bytes, output) {
            advance(bytes.length);
            output.enqueue(bytes);
        }
    }));
}

async function downloadArchive(parts, size, advance) {
    const archive = new Uint8Array(size);
    let next = 0, offset = 0;
    async function worker() {
        while (next < parts.length) {
            // Reserve the range before awaiting the request. Parts can finish in any order.
            const { Name, Bytes } = parts[next++];
            const target = archive.subarray(offset, offset + Bytes);
            offset += Bytes;
            const stream = await download(Name, advance);
            let written = 0;
            for await (const bytes of stream) {
                if (written + bytes.length > Bytes) throw new Error(Name + " is larger than expected.");
                target.set(bytes, written);
                written += bytes.length;
            }
            if (written !== Bytes) throw new Error(Name + " is incomplete.");
        }
    }
    await Promise.all(Array.from({ length: Math.min(4, parts.length) }, worker));
    return archive;
}

async function startGame() {
    if (!window.isSecureContext || location.protocol === "file:") {
        throw new Error("Serve this game over HTTPS or http://localhost to use WebGPU.");
    }
    if (!navigator.gpu) throw new Error("WebGPU is unavailable in this browser.");
    const manifest = JSON.parse(document.getElementById("parts").textContent);
    const parts = manifest.filter(p => !p.Name.startsWith("textures-"));
    let textures = [];
    if (manifest.length !== parts.length) {
        const adapter = await navigator.gpu.requestAdapter({powerPreference: "high-performance"}).catch(() => null)
            ?? await navigator.gpu.requestAdapter();
        const family = adapter?.features.has("texture-compression-bc") ? "bc7"
            : adapter?.features.has("texture-compression-astc") ? "astc" : "fallback";
        textures = manifest.filter(p => p.Name.startsWith("textures-" + family + "."));
        if (!textures.length) throw new Error("Missing " + family + " texture package.");
    }
    const textureSize = textures.reduce((sum, part) => sum + part.Bytes, 0);
    const size = parts.reduce((sum, part) => sum + part.Bytes, 0);
    const total = size + textureSize + Number(loader.dataset.wasmBytes);
    let loaded = 0;
    function advance(count) {
        loaded += count;
        const value = Math.floor(100 * loaded / total);
        if (progress.value !== value) {
            progress.value = value;
            percent.textContent = value + "%";
        }
    }
    const go = new Go();
    const [program, data, pack] = await Promise.all([
        download("game.wasm.gz", advance).then(stream => WebAssembly.instantiateStreaming(
            new Response(stream, { headers: { "Content-Type": "application/wasm" } }), go.importObject)),
        downloadArchive(parts, size, advance),
        textureSize ? downloadArchive(textures, textureSize, advance) : null
    ]);
    const geometry = document.getElementById("geometry");
    if (geometry) unpackGeometry(data, JSON.parse(geometry.textContent));
    globalThis.kaijuArchives = { "game.dat": data, textures: pack };
    const canvas = document.getElementById("kaiju");
    canvas.focus();
    message.textContent = "Starting…";
    window.addEventListener("kaiju-ready", () => {
        if (controller.signal.aborted) return;
        message.textContent = "";
        loader.hidden = true;
    }, { once: true });
    const exit = go.exit;
    go.exit = code => {
        exit(code);
        if (code) showError(new Error("Game exited with code " + code + ". See the browser console for details."));
    };
    await go.run(program.instance);
}

startGame().catch(showError);

// Kaiju WebGPU command stream v1
// Synchronously replay one draw list. The caller reuses the words immediately
// after this function returns. Keep opcodes in sync with frame_commands_js.go.
globalThis.kaijuWebDrawsV1 = function (pass, refs, words, length) {
    let i = 0;
    while (i < length) {
        switch (words[i++]) {
        case 1:
            pass.setPipeline(refs[words[i++]]);
            break;
        case 2: {
            const mesh = words[i++];
            pass.setVertexBuffer(0, refs[mesh]);
            if (refs[mesh + 1]) pass.setIndexBuffer(refs[mesh + 1], "uint32");
            break;
        }
        case 3: {
            const bindGroup = refs[words[i++]];
            const n = words[i++];
            pass.setBindGroup(0, bindGroup, words, i, n);
            i += n;
            break;
        }
        case 4:
            pass.drawIndexed(words[i++], words[i++], words[i++], 0, words[i++]);
            break;
        case 5:
            pass.draw(words[i++], words[i++]);
            break;
        default:
            throw new Error("Unknown Kaiju WebGPU command");
        }
    }
};
