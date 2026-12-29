package hub

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// The clips of a recording are listed by camera, with the camera's small copy first, and nothing else in its folder can be had.
func TestFilms(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	write(t, filepath.Join(folder, "bike", "shoot.json"), `{"format":"shoot","version":1,"id":"bike","started":{"ts":1},"devices":[{"id":"a","kind":"camera","name":"Wide","folder":"Footage/Wide"}]}`)
	write(t, filepath.Join(folder, "bike", "Footage", "Wide", "C0001.MP4"), "the whole clip")
	write(t, filepath.Join(folder, "bike", "Footage", "Wide", "Proxy", "C0001.MP4"), "small")
	code, said := ask(h, here, "GET", "/api/recordings/bike/films", "")
	if code != 200 || !strings.Contains(said, `{"camera":"Wide","clips":[{"name":"C0001.MP4","small":true}]}`) {
		t.Error(code, said)
	}
	if code, said := ask(h, here, "GET", "/api/recordings/bike/films/0/0", "", "Range", "bytes=1-3"); code != 206 || said != "mal" { // a page asks for it a piece at a time
		t.Error(code, said)
	}
	for _, not := range []string{"/bike/films/0/1", "/bike/films/1/0", "/bike/films/-1/0", "/bike/films/x/0", "/nobody/films/0/0"} {
		if code, _ := ask(h, here, "GET", "/api/recordings"+not, ""); code != 404 {
			t.Error(not, code)
		}
	}
	if code, said := ask(h, here, "GET", "/api/recordings/nobody/films", ""); code != 200 || !strings.Contains(said, `"films":[]`) {
		t.Error(code, said)
	}
}
