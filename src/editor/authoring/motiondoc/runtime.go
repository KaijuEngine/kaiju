// Package motiondoc forwards the editor's original drawing API to the runtime
// decoder so games and automation share the same composition format.
package motiondoc

import (
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/engine/motion/motiondoc"
)

func Build(a map[string]any) (*motion.Canvas, error) { return motiondoc.Build(a) }

func BuildWithImages(a map[string]any, accept func(string) bool) (*motion.Canvas, error) {
	return motiondoc.BuildWithImages(a, accept)
}

func Text(c *motion.Canvas, a map[string]any) (*motion.Shape, error) {
	return motiondoc.Text(c, a)
}

func Path(commands any) (*motion.Path, error) { return motiondoc.Path(commands) }
func StockImage(key string) bool              { return motiondoc.StockImage(key) }
func StockFont(face string) bool              { return motiondoc.StockFont(face) }
