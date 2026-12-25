package desktop

import (
	"slices"
	"testing"
)

func TestPageArgs(t *testing.T) {
	window, full := pageArgs("http://127.0.0.1:8080/", "/p", false), pageArgs("http://127.0.0.1:8080/", "/p", true)
	if slices.Contains(window, "--start-fullscreen") || !slices.Contains(full, "--start-fullscreen") || !slices.Contains(full, "--user-data-dir=/p") {
		t.Errorf("%v %v", window, full)
	}
}

func TestEachPageHasItsOwnProfile(t *testing.T) {
	a, b, c := profileName("http://127.0.0.1:8080/"), profileName("http://127.0.0.1:8000/"), profileName("http://pi.local:8080/")
	if a != "127-0-0-1-8080" || a == b || a == c {
		t.Error(a, b, c)
	}
}
