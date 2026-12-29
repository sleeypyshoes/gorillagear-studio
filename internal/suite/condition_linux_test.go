package suite

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadingLinux(t *testing.T) {
	old := sys
	defer func() { sys = old }()
	put := func(files map[string]string) {
		sys = t.TempDir()
		for name, text := range files {
			p := filepath.Join(sys, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	is := func(what, want string) {
		t.Helper()
		if got, _ := json.Marshal([]any{HowWarm(), OwnPower()}); string(got) != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	put(map[string]string{"class/thermal/thermal_zone0/type": "cpu-thermal", "class/thermal/thermal_zone0/temp": "81700", "devices/platform/soc/soc:firmware/get_throttled": "80008"})
	is("a Pi", `[{"celsius":81.7,"slowed":true,"level":"hot"},{"battery":null,"mains":null}]`)
	put(map[string]string{"class/thermal/thermal_zone0/type": "acpitz", "class/thermal/thermal_zone0/temp": "20000", "class/thermal/thermal_zone1/type": "x86_pkg_temp", "class/thermal/thermal_zone1/temp": "47000",
		"class/power_supply/AC/type": "Mains", "class/power_supply/AC/online": "0", "class/power_supply/BAT0/type": "Battery", "class/power_supply/BAT0/capacity": "71",
		"class/power_supply/mouse/type": "Battery", "class/power_supply/mouse/scope": "Device", "class/power_supply/mouse/capacity": "5"})
	is("a laptop", `[{"celsius":47},{"battery":71,"mains":false}]`)
	put(nil)
	is("one that says nothing", `[null,{"battery":null,"mains":null}]`)
}
