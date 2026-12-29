package suite

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var sys = "/sys" // another folder in a test

func line(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

// HowWarm is nil on a machine that doesn't say.
func HowWarm() *Heat {
	zones, _ := filepath.Glob(filepath.Join(sys, "class/thermal/thermal_zone*"))
	for _, z := range zones {
		switch line(filepath.Join(z, "type")) {
		case "cpu-thermal", "cpu_thermal", "x86_pkg_temp": // the others are of a battery, a Wi-Fi chip and so on
		default:
			continue
		}
		milli, err := strconv.Atoi(line(filepath.Join(z, "temp")))
		if err != nil || milli <= 0 {
			continue
		}
		var flags uint64
		if found, _ := filepath.Glob(filepath.Join(sys, "devices/platform/soc*/*firmware/get_throttled")); len(found) > 0 {
			flags, _ = strconv.ParseUint(strings.TrimPrefix(line(found[0]), "0x"), 16, 64)
		}
		return heat(milli, flags)
	}
	return nil
}

// OwnPower is of a laptop's battery and charger. A Raspberry Pi has neither here: its battery board is asked for elsewhere.
func OwnPower() Power {
	var p Power
	all, _ := filepath.Glob(filepath.Join(sys, "class/power_supply/*"))
	for _, s := range all {
		if line(filepath.Join(s, "scope")) == "Device" { // a mouse's or a keyboard's
			continue
		}
		switch line(filepath.Join(s, "type")) {
		case "Battery":
			if n, err := strconv.Atoi(line(filepath.Join(s, "capacity"))); err == nil && p.Battery == nil {
				p.Battery = &n
			}
		case "Mains":
			if on := line(filepath.Join(s, "online")); on == "1" || on == "0" {
				in := on == "1" || p.Mains != nil && *p.Mains
				p.Mains = &in
			}
		}
	}
	return p
}
