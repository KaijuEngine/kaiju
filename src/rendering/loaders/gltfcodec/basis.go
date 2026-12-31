/******************************************************************************/
/* basis.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package gltfcodec

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math/bits"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// See basis/README.md for source, licenses and the upstream C API.
//
//go:embed basis/basisu_transcoder_module_st.wasm
var basisWASM []byte

// BasisInfo checks the KTX2 header and level ranges without running the
// transcoder. The glTF texture extension covers 2D ETC1S and UASTC LDR 4x4.
func BasisInfo(data []byte) (width, height, levels int, err error) {
	if len(data) < 80 || string(data[:12]) != "\xabKTX 20\xbb\r\n\x1a\n" {
		return 0, 0, 0, errors.New("invalid KTX2 header")
	}
	u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(data[off:]) }
	u64 := func(off int) uint64 { return binary.LittleEndian.Uint64(data[off:]) }
	w, h, n := u32(20), u32(24), u32(40)
	if u32(12) != 0 || u32(16) != 1 || u32(28) != 0 || u32(32) != 0 || u32(36) != 1 {
		return 0, 0, 0, errors.New("expected a 2D Basis Universal KTX2 texture")
	}
	if w == 0 || h == 0 || uint64(w)*uint64(h) > 64<<20 || w%4 != 0 || h%4 != 0 || len(data) > 256<<20 {
		return 0, 0, 0, fmt.Errorf("unsupported KTX2 dimensions %dx%d or payload size %d", w, h, len(data))
	}
	if n == 0 || n > uint32(bits.Len32(max(w, h))) || len(data) < 80+24*int(n) {
		return 0, 0, 0, errors.New("invalid KTX2 mip count or truncated level index")
	}
	valid := func(start, size uint64) bool {
		return start >= 80+24*uint64(n) && start <= uint64(len(data)) && size <= uint64(len(data))-start
	}
	dfd, size := u32(48), u32(52)
	if size < 44 || !valid(uint64(dfd), uint64(size)) || u32(int(dfd)) != size {
		return 0, 0, 0, errors.New("invalid KTX2 data format descriptor")
	}
	model, scheme := data[dfd+12], u32(44)
	switch {
	case model == 163 && scheme == 1: // KHR_DF_MODEL_ETC1S with BasisLZ
		if u64(72) < 20+20*uint64(n) || !valid(u64(64), u64(72)) {
			return 0, 0, 0, errors.New("invalid ETC1S global data")
		}
	case model == 166 && (scheme == 0 || scheme == 2): // KHR_DF_MODEL_UASTC, optionally Zstd
	default:
		return 0, 0, 0, fmt.Errorf("unsupported KTX2 model %d or supercompression %d", model, scheme)
	}
	for i := range int(n) {
		off := 80 + i*24
		length := u64(off + 8)
		if length == 0 || !valid(u64(off), length) {
			return 0, 0, 0, fmt.Errorf("invalid KTX2 level %d range", i)
		}
		if model == 166 {
			size := uint64((max(1, w>>i)+3)/4) * uint64((max(1, h>>i)+3)/4) * 16
			if u64(off+16) != size || (scheme == 0 && length != size) {
				return 0, 0, 0, fmt.Errorf("unexpected UASTC level %d size", i)
			}
		}
	}
	return int(w), int(h), int(n), nil
}

// DecodeBasis returns the base mip as a lossless PNG for image-only consumers.
func DecodeBasis(data []byte) ([]byte, error) {
	w, h, pixels, err := DecodeBasisRGBA(data)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = png.Encode(&b, &image.NRGBA{Pix: pixels, Stride: w * 4, Rect: image.Rect(0, 0, w, h)})
	return b.Bytes(), err
}

// DecodeBasisRGBA returns straight-alpha RGBA8 pixels of the base level.
func DecodeBasisRGBA(data []byte) (width, height int, pixels []byte, err error) {
	w, h, mips, err := transcodeBasis(data, basisRGBA)
	if err != nil {
		return 0, 0, nil, err
	}
	return w, h, mips[0], nil
}

// DecodeBasisBC7 returns all supplied levels as BC7 blocks, largest first.
func DecodeBasisBC7(data []byte) (width, height int, mips [][]byte, err error) {
	return transcodeBasis(data, basisBC7)
}

// DecodeBasisASTC returns all supplied levels as ASTC LDR 4x4 blocks, largest first.
func DecodeBasisASTC(data []byte) (width, height int, mips [][]byte, err error) {
	return transcodeBasis(data, basisASTC)
}

// BT_TF_* constants in basisu_wasm_api_common.h.
const (
	basisBC7  = 6
	basisASTC = 10
	basisRGBA = 13
)

type basisModule struct {
	r        wazero.Runtime
	compiled wazero.CompiledModule
}

// Compile once. Every concurrent decode gets its own guest instance.
var basisRuntime = sync.OnceValues(func() (basisModule, error) {
	ctx := context.Background()
	// 768 MiB covers input, RGBA output and decoder scratch space.
	const maxPages = (768 << 20) / (64 << 10)
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(maxPages).WithCloseOnContextDone(true))
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		return basisModule{}, err
	}
	m, err := r.CompileModule(ctx, basisWASM)
	return basisModule{r, m}, err
})

// Initializing the transcoder lookup tables takes considerably longer than
// decoding a small texture. Keep at most one warm instance between jobs,
// dropping it after any error or if decoding grew its heap beyond 32 MiB.
var warmBasis = make(chan api.Module, 1)

func (rt basisModule) acquire(ctx context.Context) (api.Module, error) {
	select {
	case mod := <-warmBasis:
		return mod, nil
	default:
	}
	mod, err := rt.r.InstantiateModule(ctx, rt.compiled, wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize"))
	if err != nil {
		return nil, fmt.Errorf("instantiate Basis transcoder: %w", err)
	}
	if _, err = mod.ExportedFunction("bt_init").Call(ctx, 0); err != nil {
		mod.Close(ctx)
		return nil, fmt.Errorf("Basis initialization: %w", err)
	}
	return mod, nil
}

func transcodeBasis(data []byte, format uint64) (int, int, [][]byte, error) {
	w, h, n, err := BasisInfo(data)
	if err != nil {
		return 0, 0, nil, err
	}
	rt, err := basisRuntime()
	if err != nil {
		return 0, 0, nil, fmt.Errorf("Basis transcoder: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	mod, err := rt.acquire(ctx)
	if err != nil {
		return 0, 0, nil, err
	}
	reusable := false
	defer func() {
		if reusable {
			select {
			case warmBasis <- mod:
				return
			default:
			}
		}
		mod.Close(ctx)
	}()
	call := func(name string, args ...uint64) (uint64, error) {
		v, e := mod.ExportedFunction(name).Call(ctx, args...)
		if e != nil {
			return 0, fmt.Errorf("Basis %s: %w", name, e)
		}
		if v[0] == 0 {
			return 0, fmt.Errorf("Basis %s failed", name)
		}
		return v[0], nil
	}
	src, err := call("bt_alloc", uint64(len(data)))
	if err != nil {
		return 0, 0, nil, err
	}
	if !mod.Memory().Write(uint32(src), data) {
		return 0, 0, nil, errors.New("Basis input exceeds guest memory")
	}
	handle, err := call("bt_ktx2_open", src, uint64(len(data)))
	if err != nil {
		return 0, 0, nil, err
	}
	if _, err = call("bt_ktx2_start_transcoding", handle); err != nil {
		return 0, 0, nil, err
	}

	// BC7 and ASTC each use 16 bytes per 4x4 block. Reuse one guest
	// allocation across all levels, copying each result before the next call.
	if format == basisRGBA {
		n = 1
	}
	var dst, flags uint64
	if format == basisBC7 {
		flags = 8192 // BT_DECODE_FLAGS_BC7_EXACT_OPAQUE_ALPHA
	}
	mips := make([][]byte, n)
	for i := range n {
		x, y := max(1, w>>i), max(1, h>>i)
		units, stride := ((x+3)/4)*((y+3)/4), 16
		if format == basisRGBA {
			units, stride = x*y, 4
		}
		if i == 0 {
			dst, err = call("bt_alloc", uint64(units*stride))
			if err != nil {
				return 0, 0, nil, err
			}
		}
		const auto = 0xffffffff
		if _, err = call("bt_ktx2_transcode_image_level", handle, uint64(i), 0, 0, dst, uint64(units), format, flags, 0, 0, auto, auto, 0); err != nil {
			return 0, 0, nil, fmt.Errorf("KTX2 level %d: %w", i, err)
		}
		raw, ok := mod.Memory().Read(uint32(dst), uint32(units*stride))
		if !ok {
			return 0, 0, nil, errors.New("Basis output exceeds guest memory")
		}
		mips[i] = bytes.Clone(raw)
	}
	if mod.Memory().Size() <= 32<<20 {
		// The KTX2 decoder borrows src until its handle is closed.
		closeFile := mod.ExportedFunction("bt_ktx2_close")
		free := mod.ExportedFunction("bt_free")
		_, closeErr := closeFile.Call(ctx, handle)
		_, srcErr := free.Call(ctx, src)
		_, dstErr := free.Call(ctx, dst)
		reusable = closeErr == nil && srcErr == nil && dstErr == nil
	}
	return w, h, mips, nil
}
