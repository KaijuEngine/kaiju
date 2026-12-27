/******************************************************************************/
/* content_id.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_id

import (
	"kaijuengine.com/engine/encoding/pod"
)

type Animation string
type Css string
type Font string
type Html string
type Kui string
type Material string
type Mesh string
type Motion string
type RVT string
type Music string
type Effect string
type RenderPass string
type ShaderPipeline string
type Shader string
type Sound string
type TableOfContents string
type Template string
type Texture string
type Stage string

func init() {
	pod.Register(Animation(""))
	pod.Register(Css(""))
	pod.Register(Font(""))
	pod.Register(Html(""))
	pod.Register(Kui(""))
	pod.Register(Material(""))
	pod.Register(Mesh(""))
	pod.Register(Motion(""))
	pod.Register(RVT(""))
	pod.Register(Music(""))
	pod.Register(Effect(""))
	pod.Register(RenderPass(""))
	pod.Register(ShaderPipeline(""))
	pod.Register(Shader(""))
	pod.Register(Sound(""))
	pod.Register(TableOfContents(""))
	pod.Register(Template(""))
	pod.Register(Texture(""))
	pod.Register(Stage(""))
}
