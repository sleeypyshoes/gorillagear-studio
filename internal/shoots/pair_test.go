package shoots

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestIsModel(t *testing.T) {
	for _, c := range []struct {
		name, model string
		want        bool
	}{
		{"A7 IV", "ILCE-7M4", true}, {"Sony α7 IV wide", "ILCE-7M4", true}, {"ILCE-7M4", "ILCE-7M4", true}, {"A7 III", "ILCE-7M4", false}, {"A7", "ILCE-7M4", false},
		{"A7 IV", "ILCE-7", false}, {"Sony A7", "ILCE-7", true}, {"A7S III", "ILCE-7SM3", true}, {"FX3 close", "ILME-FX3", true}, {"", "ILCE-7M4", false}, {"Wide", "", false},
	} {
		if got := isModel(c.name, c.model); got != c.want {
			t.Errorf("%q, %q: got %v", c.name, c.model, got)
		}
	}
}

func TestPair(t *testing.T) {
	camera := func(id, name string) Device { return Device{ID: id, Kind: "camera", Name: name} }
	mic := Device{ID: "prompter-mic", Kind: "recorder", Name: "Prompter mic"}
	for _, c := range []struct {
		what    string
		devices []Device
		names   map[string]string
		cameras []string
		want    []string
	}{
		{"one camera, whatever it is called", []Device{camera("camera-a", "ILCE-7M4"), mic}, map[string]string{"4f": "Main"}, []string{"4f"}, []string{"camera-a"}},
		{"the same id", []Device{camera("4f", "ILCE-7M4"), camera("camera-b", "GoPro")}, nil, []string{"4f"}, []string{"4f"}},
		{"by name and model", []Device{camera("camera-a", "ILCE-7M3"), camera("camera-b", "ILCE-7M4"), camera("camera-c", "Top")}, map[string]string{"1": "A7 IV", "2": "top", "3": "A7 III"}, []string{"1", "2", "3"}, []string{"camera-b", "camera-c", "camera-a"}},
		{"two alike can't be told apart", []Device{camera("camera-a", "ILCE-7M4"), camera("camera-b", "ILCE-7M4")}, map[string]string{"1": "A7 IV left", "2": "A7 IV right"}, []string{"1", "2"}, []string{"1", "2"}},
		{"never a recorder", []Device{mic}, map[string]string{"1": "Prompter mic"}, []string{"1"}, []string{"1"}},
	} {
		takes := []Take{{Cameras: append([]string{}, c.cameras...), Cuts: []Cut{{c.cameras[0], 1}}}}
		pair(c.devices, takes, c.names)
		if !reflect.DeepEqual(takes[0].Cameras, c.want) || takes[0].Cuts[0].Camera != c.want[0] {
			t.Errorf("%s: got %+v", c.what, takes[0])
		}
	}
}

func TestAShootWhoseClipsCameFromACard(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "Dawn", "take.json"), `{"format":"take","version":1,"started":{"ts":1000},"ended":{"ts":9000},"cameras":[{"id":"4f297b6d","name":"A7 IV"}],"events":[]}`)
	write(t, filepath.Join(root, "Dawn", "shoot.json"), `{"format":"shoot","version":1,"devices":[{"id":"camera-a","kind":"camera","name":"ILCE-7M4"},{"id":"prompter-mic","kind":"recorder","name":"Prompter mic"}],"takes":[{"id":"1","log":"take.json"}]}`)
	var l Lister
	if got := l.List([]string{root})[0]; len(got.Takes) != 1 || got.Takes[0].Cameras[0] != "camera-a" {
		t.Errorf("got %+v", got)
	}
}
