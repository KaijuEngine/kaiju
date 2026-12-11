package integration_testing

import (
	"fmt"
	"image/color"
	"log/slog"
	"os"
	"runtime"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/rendering"
)

func init() { tests["css-paint"] = integrationTestCSSPaint }

// Sample interiors to avoid edge antialiasing and validate the composited
// framebuffer, including an overlapping child inside an isolated opacity group.
func integrationTestCSSPaint(host *engine.Host) {
	man := new(ui.Manager)
	man.Init(host)
	doc := markup.DocumentFromHTMLString(man, `<!doctype html><html><head><style>
        body {margin:0; background-color:black}
        div {position:absolute; width:90px; height:70px;top:20px;left:20px}
        #a,#c {background-color:red}
        #b {left:50px;background-image:linear-gradient(blue,blue)}
        #c {left:80px;width:30px}
        #group {left:180px;opacity:.5;background-color:red}
        #child {top:10px;left:20px;width:45px;height:45px;background-color:lime}
        #nested {top:15px;left:5px;width:10px;height:10px;opacity:.5;background-color:blue}
        #preview {left:20px;top:130px;width:100px;height:70px;overflow:hidden}
        #moved {left:300px;background-color:white;transform:translateX(50px)}
        </style></head><body><div id="a"></div><div id="b"></div><div id="c"></div>
        <div id="group"><div id="child"><div id="nested"></div></div></div><div id="moved"></div><div id="preview"></div></body></html>`, "", nil, nil, nil)
	// The editor UI workspace roots a separate preview manager in its own DOM.
	preview := new(ui.Manager)
	preview.Init(host)
	container, _ := doc.GetElementById("preview")
	embedded := markup.DocumentFromHTMLString(preview, `<!doctype html><html><head><style>body{margin:0} #swatch{width:45px;height:45px}.painted{background-color:yellow}</style></head><body><div id="swatch"></div><script>document:getElementById("swatch"):setAttribute("class","painted")</script></body></html>`, "", nil, nil, container)
	host.RunAfterFrames(12, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			slog.Error("CSS paint screenshot", "error", err)
			os.Exit(1)
		}
		if err = writeScreenshotImage(img, "integration_test_css_paint.png"); err != nil {
			panic(err)
		}
		problems := 0
		for _, sample := range []struct {
			id      string
			x, y    int
			r, g, b byte
		}{
			{"a", 30, 50, 255, 0, 0}, {"b", 60, 50, 0, 0, 255}, {"c", 90, 50, 255, 0, 0},
			{"group", 185, 50, 128, 0, 0}, {"child", 225, 50, 0, 128, 0},
			{"preview", 35, 145, 255, 255, 0},
			{"nested", 210, 47, 0, 64, 64},
			{"moved", 310, 50, 0, 0, 0}, {"moved", 410, 50, 255, 255, 255},
		} {
			scale := rendering.UIScale
			x, y := int(float32(sample.x)*scale), int(float32(sample.y)*scale)
			pix := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			// The swapchain can apply sRGB transfer to linear half intensity.
			matches := func(got, want byte) bool {
				d := int(got) - int(want)
				return d >= -6 && d <= 6 || want == 128 && got >= 182 && got <= 193 || want == 64 && got >= 131 && got <= 143
			}
			if !matches(pix.R, sample.r) || !matches(pix.G, sample.g) || !matches(pix.B, sample.b) {
				el, _ := doc.GetElementById(sample.id)
				slog.Error("CSS pixel mismatch", "box", sample.id, "x", x, "y", y, "actual", fmt.Sprint(pix), "model", el.UI.PaintModel())
				problems++
			}
		}
		runtime.KeepAlive(preview)
		runtime.KeepAlive(embedded)
		runtime.KeepAlive(man)
		if problems > 0 {
			os.Exit(1)
		}
		os.Exit(0)
	})
}
