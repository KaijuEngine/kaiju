//go:build !amd64

/******************************************************************************/
/* bitmap.pure.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package bitmap

func CountASM(b Bitmap) int { return Count(b) }

func CountASMUsingTable(b Bitmap) int { return Count(b) }
