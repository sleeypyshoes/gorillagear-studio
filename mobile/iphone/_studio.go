package main

// Put beside main.go only while building for an iPhone (build.sh's overlay; Go passes over a name that starts with _): there Studio is a library, not a program.

import "C"

import (
	"os"
	"strings"
)

// StudioMain takes lines of NAME=value, an empty one, and then the words Studio is started with.
//
//export StudioMain
func StudioMain(all *C.char) {
	surroundings, words, _ := strings.Cut(C.GoString(all), "\n\n")
	for _, line := range strings.Split(surroundings, "\n") {
		if name, value, ok := strings.Cut(line, "="); ok {
			os.Setenv(name, value)
		}
	}
	os.Args = strings.Split(words, "\n")
	main()
}
