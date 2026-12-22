//go:build editor

/******************************************************************************/
/* integration_testing_editor.go                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
)

func (IntegrationGame) ContentDatabase() (assets.Database, error) {
	if engine.LaunchParams.IntegrationTest == "game-display" {
		return &gameDisplayAssets{}, nil
	}
	if engine.LaunchParams.IntegrationTest == "ray-profile" || engine.LaunchParams.IntegrationTest == "ray-basic" {
		return &rayProfileAssets{}, nil
	}
	if engine.LaunchParams.IntegrationTest == "uiconform" || engine.LaunchParams.IntegrationTest == "ui-game" {
		return &conformanceAssets{}, nil
	}
	// TODO:  Only do this if it is the editor, otherwise use standard content
	return &editor_embedded_content.EditorContent{}, nil
}
