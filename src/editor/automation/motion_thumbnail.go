package automation

import (
	"bytes"
	"context"
	"image/png"

	"kaijuengine.com/engine/motion"
)

// RenderMotionThumbnail reuses the capture renderer and its bounded media
// database. The midpoint avoids the common blank entrance and exit frames.
func RenderMotionThumbnail(ctx context.Context, doc *Document, canvas *motion.Canvas) ([]byte, error) {
	media, _ := motionAssets(doc)
	canvas.SetAssets(media)
	frame, err := canvas.PreviewAt(ctx, 320, 180, canvas.Duration()/2)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, frame); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
