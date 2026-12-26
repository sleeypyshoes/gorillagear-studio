package main

// Put beside main.go only while building for an iPhone (try_it.sh's overlay; Go passes over a name that starts with _): there Studio is a library, not a program.

import "C"

import (
	"os"
	"strings"
)

//export StudioMain
func StudioMain(args *C.char) {
	os.Args = strings.Split(C.GoString(args), "\n")
	main()
}
