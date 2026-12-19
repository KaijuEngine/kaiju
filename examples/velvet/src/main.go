//go:build !android && !darwin

/******************************************************************************/
/* main.go                                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package main

import "os"

func main() {
	if !prepareLaunch() {
		return
	}
	if err := _main(nil); err != nil {
		os.Exit(1)
	}
}
