//go:build !editor && !generator

/******************************************************************************/
/* raw_game.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package build

// The game bootstrap sets these before launching the host. A runtime SDK
// can be shared by games with different titles and archive settings.
var Title = GameTitleRawGame
var ArchiveEncryptionKey string
