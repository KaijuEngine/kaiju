// Copyright (c) 2015-present Brent Farris. MIT License.

package compression

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"maps"
	"math"
	"math/bits"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"golang.org/x/image/draw"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/textures"
)

type Report struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Target string `json:"target"`
	Usage  string `json:"usage"`
	Effective
	MipLevels    int    `json:"mipLevels"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	OutputWidth  int    `json:"outputWidth"`
	OutputHeight int    `json:"outputHeight"`
	Input        int    `json:"inputBytes"`
	Output       int    `json:"outputBytes"`
	GPU          int    `json:"gpuBytes"`
	OriginalGPU  int    `json:"originalGPUBytes"`
	Encoding     string `json:"encoding"`
	Reason       string `json:"reason"`
	Review       bool   `json:"review"`
	Suggest      int    `json:"suggestedLimit,omitempty"`
	Error        Diff   `json:"errorMetrics"`
}

func gpuSize(w, h int, blocks bool) int {
	total := 0
	for w > 0 && h > 0 {
		if blocks {
			total += textures.BlockBytes(w, h)
		} else {
			total += w * h * 4
		}
		if w == 1 && h == 1 {
			break
		}
		w, h = max(1, w/2), max(1, h/2)
	}
	return total
}

func resample(src *image.NRGBA, w, h int, usage string) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Interpolate color in linear light. Normal maps are linear vectors.
	if usage == "color" && src.Opaque() {
		lut := [256]uint16{}
		for i := range lut {
			v := float64(i) / 255
			if v <= 0.04045 {
				v /= 12.92
			} else {
				v = math.Pow((v+0.055)/1.055, 2.4)
			}
			lut[i] = uint16(v*65535 + 0.5)
		}
		lin := image.NewRGBA64(src.Bounds())
		for i, v := range src.Pix {
			u := lut[v]
			lin.Pix[i*2] = byte(u >> 8)
			lin.Pix[i*2+1] = byte(u)
		}
		small := image.NewRGBA64(out.Bounds())
		draw.BiLinear.Scale(small, small.Bounds(), lin, lin.Bounds(), draw.Src, nil)
		var table [65536]byte
		j := 0
		for i := range table {
			if j < 255 && i*2 > int(lut[j])+int(lut[j+1]) {
				j++
			}
			table[i] = byte(j)
		}
		for i := range out.Pix {
			out.Pix[i] = table[int(small.Pix[i*2])*256+int(small.Pix[i*2+1])]
		}
	} else {
		draw.BiLinear.Scale(out, out.Bounds(), src, src.Bounds(), draw.Src, nil)
		if usage == "normal" {
			renormalize(out)
		}
	}
	return out
}

func Inspect(a db.CachedContent, policy Policy, target, use string, raw []byte) Report {
	r := Report{ID: a.Id(), Path: a.Path, Target: target, Effective: policy.Resolve(a, target), Input: len(raw), Output: len(raw), Encoding: "original"}
	if r.Values["usage"] != "auto" {
		use = r.Values["usage"]
	}
	if use == "" {
		use = "unknown"
	}
	r.Usage = use
	r.Review = use == "unknown" || use == "mixed"
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err == nil {
		r.Width, r.Height = cfg.Width, cfg.Height
	}
	w, h := r.Width, r.Height
	r.OutputWidth, r.OutputHeight = w, h
	if w > 0 && h > 0 && w <= 16384 && h <= 16384 {
		r.OriginalGPU = gpuSize(w, h, false)
		r.GPU = r.OriginalGPU
	}
	switch {
	case a.Config.Type != "Texture" || len(raw) < 26 || !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) || raw[24] != 8 || raw[25] != 2 && raw[25] != 6 || err != nil || w > 8192 || h > 8192 || w*h > 16<<20:
		r.Reason = "Preserve source format or precision"
	case a.Config.Texture != nil && !a.Config.Texture.IsEmpty() || a.Filter() == "Nearest":
		r.Reason = "Sprite layout or nearest sampling needs original pixels"
	case use == "unknown" || use == "mixed":
		r.Review = true
		r.Reason = "Missing or conflicting material bindings"
	case use == "data" || use == "mutable" || use == "ui" || use == "mask":
		r.Reason = "Preserve exact channels and dimensions"
	default:
		if limit, _ := strconv.Atoi(r.Values["resolution"]); limit > 0 && max(w, h) > limit {
			r.OutputWidth = max(1, (w*limit+max(w, h)/2)/max(w, h))
			r.OutputHeight = max(1, (h*limit+max(w, h)/2)/max(w, h))
		}
		if max(r.OutputWidth, r.OutputHeight) >= 2048 {
			r.Suggest = 1024
			if max(r.OutputWidth, r.OutputHeight) >= 4096 {
				r.Suggest = 2048
			}
		}
	}
	r.MipLevels = bits.Len(uint(max(r.OutputWidth, r.OutputHeight)))
	return r
}

// Round noisy low bits without changing channel extremes or neutral normals.
// Verify decoded error against the source, including normal direction.
func nearLossless(img *image.NRGBA, normal, compact bool) ([]byte, Diff, error) {
	step := 4
	if compact {
		step = 10
	}
	quant := image.NewNRGBA(img.Rect)
	for i, v := range img.Pix {
		n := int(v)
		if n != 0 && n != 255 {
			n = min(255, max(0, 128+int(math.Round(float64(n-128)/float64(step)))*step))
		}
		quant.Pix[i] = byte(n)
	}
	diff := compare(img.Pix, quant.Pix, normal)
	if !diff.acceptable(compact) {
		return nil, diff, nil
	}
	var buf bytes.Buffer
	err := png.Encode(&buf, quant)
	return buf.Bytes(), diff, err
}

func Cook(ctx context.Context, r Report, raw []byte, supportsBlocks bool) (Report, []byte, error) {
	return cook(ctx, r, raw, supportsBlocks, "")
}
func cook(ctx context.Context, r Report, raw []byte, supportsBlocks bool, tool string) (Report, []byte, error) {
	out, data, err := cookImage(ctx, r, raw, supportsBlocks, tool)
	if err == nil && r.Reason == "" && r.Values["mips"] == "base" {
		if !supportsBlocks {
			out.Review = true
			out.Reason = "Update the project SDK to disable mip generation"
		} else {
			out.MipLevels = 1
			out.GPU = out.OutputWidth * out.OutputHeight * 4
			if out.Encoding == "portable" {
				out.GPU = textures.BlockBytes(out.OutputWidth, out.OutputHeight)
			} else {
				data = append([]byte(textures.BaseRaster), data...)
				if out.Encoding == "original" {
					out.Encoding = "png"
				}
				out.Output = len(data)
			}
		}
	}
	return out, data, err
}

func cookImage(ctx context.Context, r Report, raw []byte, supportsBlocks bool, tool string) (Report, []byte, error) {
	if r.Reason != "" {
		return r, raw, nil
	}
	decoded, err := textures.ReadDataPNG(raw)
	if err != nil {
		return r, nil, err
	}
	img := &image.NRGBA{Pix: decoded.Mem, Stride: r.Width * 4, Rect: image.Rect(0, 0, r.Width, r.Height)}
	w, h := r.OutputWidth, r.OutputHeight
	resized := w != r.Width || h != r.Height
	best := raw
	if resized {
		img = resample(img, w, h, r.Usage)
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			return r, nil, err
		}
		best = b.Bytes()
		r.Encoding = "png"
		r.Output = len(best)
		r.GPU = gpuSize(w, h, false)
	}
	if tool != "" {
		if b := SmallerWebTexture(ctx, tool, best, false); b != nil {
			best = b
			r.Output = len(b)
			r.Encoding = "webp"
		}
	}
	if r.Values["quality"] == "lossless" || !img.Opaque() {
		r.Reason = "Preserve alpha and exact output pixels"
		return r, best, nil
	}
	compact := r.Values["quality"] == "compact"
	format, priority := r.Values["format"], r.Values["priority"]
	// In download mode compare the actual encoded JPEG, not an assumed ratio.
	// Keep vector maps out of chroma-subsampled encoders.
	if r.Usage == "color" && format != "blocks" && (priority == "download" || format == "raster") {
		for _, q := range []int{96, 90, 80} {
			if !compact && q < 90 {
				break
			}
			if err := ctx.Err(); err != nil {
				return r, nil, err
			}
			var buf bytes.Buffer
			if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
				return r, nil, err
			}
			if buf.Len() >= len(best) {
				continue
			}
			d, err := textures.ReadImage(buf.Bytes(), ".jpg")
			if err != nil || len(d.Mem) != len(img.Pix) {
				continue
			}
			diff := compare(img.Pix, d.Mem, false)
			if !diff.acceptable(compact) {
				break
			}
			best = buf.Bytes()
			r.Output = len(best)
			r.Encoding = fmt.Sprintf("jpeg-%d", q)
			r.Error = diff
		}
	}
	if priority == "download" && format != "blocks" && w*h >= 1024 {
		data, diff, err := nearLossless(img, r.Usage == "normal", compact)
		if err != nil {
			return r, nil, err
		}
		kind := "bounded-png"
		if tool != "" && data != nil {
			if b := SmallerWebTexture(ctx, tool, data, false); b != nil {
				data = b
				kind = "bounded-webp"
			}
		}
		if data != nil && len(data) < len(best) {
			best = data
			r.Output = len(best)
			r.Encoding = kind
			r.Error = diff
		}
	}
	if supportsBlocks && format != "raster" && w%4 == 0 && h%4 == 0 && w*h >= 256 {
		// In automatic Web mode spend at most 32 KiB extra for at least
		// 1 MiB of GPU savings. An explicit download preference never does.
		allowance := 0
		if r.Sources["priority"] == "default" && r.GPU-gpuSize(w, h, true) >= 1<<20 {
			allowance = 32 << 10
		}
		chain, diff, err := encodeBlocks(ctx, img, r.Usage, compact)
		if err != nil {
			return r, nil, err
		}
		if chain != nil {
			if r.Values["mips"] == "base" {
				chain.Levels = chain.Levels[:1]
			}
			packed := pack(chain)
			if priority == "download" && format != "blocks" && len(packed) > len(best)+allowance {
				r.Reason = "Raster transfers fewer bytes than GPU blocks"
				return r, best, nil
			}
			best = packed
			r.Encoding = "portable"
			r.Output = len(best)
			r.GPU = gpuSize(w, h, true)
			r.Error = diff
			r.Reason = "BC7 and ASTC pass the quality checks"
			return r, best, nil
		}
		r.Reason = "Block error exceeds the quality limit"
	}
	if r.Reason == "" {
		r.Reason = "Smallest acceptable raster"
	}
	if format == "blocks" {
		r.Review = true
		if !supportsBlocks {
			r.Reason = "Update the project SDK to load GPU blocks"
		}
	}
	return r, best, nil
}

// Long runs of identical emission blocks can be cheaper than a raster
// even with the entire mip chain. Measure the actual payload.
func pack(chain *textures.BlockChain) []byte {
	raw := chain.Encode(textures.Portable)
	var buf bytes.Buffer
	buf.Write(raw[:16])
	zw := zlib.NewWriter(&buf)
	zw.Write(raw[16:])
	zw.Close()
	if buf.Len() >= len(raw) {
		return raw
	}
	buf.Bytes()[7] = 1
	return buf.Bytes()
}

const cacheDir = ".kaiju/texture-build"

func Cached(ctx context.Context, root *pfs.FileSystem, r Report, raw []byte, blocks bool) (Report, []byte, error) {
	tool := ""
	if r.Target == "web" {
		tool = webTool()
	}
	if r.Reason != "" && tool == "" {
		return r, raw, nil
	}
	// Delivery selects the outer package only. Reuse the measured
	// candidate when switching between universal and specialized.
	keyReport := r
	keyReport.Values = maps.Clone(r.Values)
	keyReport.Sources = maps.Clone(r.Sources)
	delete(keyReport.Values, "delivery")
	delete(keyReport.Sources, "delivery")
	info, _ := json.Marshal(keyReport)
	key := fmt.Sprintf("%s/%x", cacheDir, sha256.Sum256(fmt.Appendf(info, "/v3/%s/%t/%x", tool, blocks, sha256.Sum256(raw))))
	if data, err := root.ReadFile(key); err == nil {
		header, body, ok := bytes.Cut(data, []byte{'\n'})
		var saved struct {
			Report Report
			Sum    [32]byte
		}
		if ok && len(header) < 65536 && json.Unmarshal(header, &saved) == nil && saved.Sum == sha256.Sum256(body) && saved.Report.ID == r.ID && saved.Report.Output == len(body) {
			saved.Report.Effective = r.Effective
			return saved.Report, body, nil
		}
	}
	var result []byte
	var err error
	if r.Reason != "" {
		result = raw
		if b := SmallerWebTexture(ctx, tool, raw, false); b != nil {
			result = b
			r.Output = len(b)
			r.Encoding = "webp"
		}
	} else {
		r, result, err = cook(ctx, r, raw, blocks, tool)
	}
	if err != nil {
		return r, nil, err
	}
	if ctx.Err() != nil {
		return r, nil, ctx.Err()
	}
	header, _ := json.Marshal(struct {
		Report Report
		Sum    [32]byte
	}{r, sha256.Sum256(result)})
	temp := key + "." + uuid.NewV7().String()
	if root.MkdirAll(cacheDir, 0755) == nil {
		if root.WriteFile(temp, append(append(header, '\n'), result...), 0644) == nil {
			if root.Rename(temp, key) != nil {
				root.Remove(temp)
			}
		}
	}
	return r, result, nil
}

func Analyze(ctx context.Context, root *pfs.FileSystem, assets []db.CachedContent, p Policy, target, id string, cook bool, progress func()) ([]Report, error) {
	if !slices.Contains(Targets, target) {
		return nil, errors.New("unsupported build target")
	}
	uses := Uses(root, assets)
	_, err := root.ReadEngineFile("rendering/textures/blocks.go")
	blocks := err == nil
	rows := []Report{}
	for _, a := range assets {
		if !a.IsTexture() || a.Missing || id != "" && id != a.Id() && id != a.Path && !strings.HasPrefix(filepath.ToSlash(a.Path), strings.TrimSuffix(id, "/")+"/") {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, err := root.ReadFile(a.ContentPath())
		if err != nil {
			return nil, err
		}
		r := Inspect(a, p, target, uses[a.Id()], raw)
		if cook {
			r, _, err = Cached(ctx, root, r, raw, blocks)
			if err != nil {
				return nil, err
			}
		}
		rows = append(rows, r)
		if progress != nil {
			progress()
		}
	}
	if id != "" && len(rows) == 0 {
		return nil, errors.New("texture not found")
	}
	slices.SortFunc(rows, func(a, b Report) int {
		if d := (b.Input - b.Output) - (a.Input - a.Output); d != 0 {
			return d
		}
		if a.Input != b.Input {
			return b.Input - a.Input
		}
		return strings.Compare(a.Path, b.Path)
	})
	return rows, nil
}
