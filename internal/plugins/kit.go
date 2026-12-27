package plugins

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const codeFile = "kit.js"

// Kit is what a plug-in that controls something says about it. It reaches one device, the one the person picks, in one way.
type Kit struct {
	Device  string    `json:"device"`
	Connect Connect   `json:"connect"`
	Light   *KitLight `json:"light,omitempty"`
}

type Connect struct {
	How   string `json:"how"`
	Ports []int  `json:"ports,omitempty"` // on the network: the first is the usual one
	HTTPS bool   `json:"https,omitempty"`
	// Bluetooth: what the device's name starts with, or a service it says it has. Only such devices are ever offered.
	Names    []string `json:"names,omitempty"`
	Services []string `json:"services,omitempty"`
	// More the person fills in, such as the device's own password.
	Fields []Field `json:"fields,omitempty"`
}

type Field struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Placeholder string `json:"placeholder,omitempty"`
	Secret      bool   `json:"secret,omitempty"`
}

type KitLight struct {
	Colour bool   `json:"colour"`
	Kelvin [2]int `json:"kelvin"`
}

var devices = map[string]string{"camera": "Add a camera and control it", "light": "Add a light and control it",
	"slider": "Add a slider and move it", "gimbal": "Add a gimbal and turn it", "other": "Add a device and control it"}

var (
	keyRule  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	nameRule = regexp.MustCompile(`^[^|,\x00-\x1f]{2,40}$`)
	uuidRule = regexp.MustCompile(`^([0-9a-f]{4}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	network  = []string{"http", "tcp", "udp"}
)

func (k Kit) check() error {
	c := k.Connect
	online, bluetooth := slices.Contains(network, c.How), c.How == "bluetooth"
	switch {
	case devices[k.Device] == "":
		return errors.New(`"device" must be "camera", "light", "slider", "gimbal" or "other"`)
	case !online && !bluetooth && c.How != "none":
		return errors.New(`"how" must be "http", "tcp", "udp", "bluetooth" or "none"`)
	case online && (len(c.Ports) == 0 || len(c.Ports) > 4):
		return errors.New(`"ports" must list the 1 to 4 ports it uses on the device`)
	case slices.ContainsFunc(c.Ports, func(p int) bool { return p < 1 || p > 65535 }):
		return errors.New(`"ports" must be numbers from 1 to 65535`)
	case !online && len(c.Ports) > 0 || c.How != "http" && c.HTTPS:
		return errors.New(`"ports" is only for "http", "tcp" and "udp", and "https" only for "http"`)
	case bluetooth && len(c.Names)+len(c.Services) == 0:
		return errors.New(`Bluetooth needs "names" (what the device's name starts with) or "services", so that only that kind of device is offered`)
	case !bluetooth && len(c.Names)+len(c.Services) > 0:
		return errors.New(`"names" and "services" are only for Bluetooth`)
	case len(c.Names) > 10 || slices.ContainsFunc(c.Names, func(n string) bool { return !nameRule.MatchString(n) || strings.TrimSpace(n) != n }):
		return errors.New(`"names" must be up to 10 starts of names, 2 to 40 letters each`)
	case len(c.Services) > 10 || slices.ContainsFunc(c.Services, func(s string) bool { return !uuidRule.MatchString(s) }):
		return errors.New(`"services" must be up to 10 Bluetooth service ids in small letters, such as "180f" or a full one`)
	case len(c.Fields) > 6:
		return errors.New(`"fields" can hold up to 6`)
	case (k.Device == "light") != (k.Light != nil):
		return errors.New(`a light needs "light": {"colour": true or false, "kelvin": [lowest, highest]}, and nothing else has it`)
	case k.Light != nil && (k.Light.Kelvin[0] < 1000 || k.Light.Kelvin[1] > 20000 || k.Light.Kelvin[0] > k.Light.Kelvin[1]):
		return errors.New(`"kelvin" must be the lowest and highest, from 1000 to 20000`)
	}
	for _, f := range c.Fields {
		if !keyRule.MatchString(f.Key) || f.Key == "address" || f.Key == "name" || strings.TrimSpace(f.Label) == "" || len(f.Label) > 80 {
			return fmt.Errorf(`the field %q needs a key in small letters and a label of up to 80. "address" and "name" are taken`, f.Key)
		}
	}
	return nil
}

// uses is what it controls and how it reaches it, in the words that are agreed to. multicam/kit/plugins.py makes the same ones.
func (k Kit) uses() []string {
	list := []string{"kit." + k.Device}
	c := k.Connect
	switch c.How {
	case "http", "tcp", "udp":
		ports := slices.Clone(c.Ports)
		slices.Sort(ports)
		how := c.How
		if c.HTTPS {
			how = "https"
		}
		list = append(list, "reach."+how+":"+strings.Trim(strings.Join(strings.Fields(fmt.Sprint(slices.Compact(ports))), ","), "[]"))
	case "bluetooth":
		names, services := slices.Clone(c.Names), slices.Clone(c.Services)
		slices.Sort(names)
		slices.Sort(services)
		list = append(list, "reach.bluetooth:"+strings.Join(names, ",")+"|"+strings.Join(services, ","))
	}
	return list
}

func (k Kit) wants() []string {
	list := []string{devices[k.Device]}
	c := k.Connect
	switch c.How {
	case "none":
		return append(list, "Nothing else. It isn’t connected to anything")
	case "bluetooth":
		what := "Bluetooth devices it can recognise"
		if len(c.Names) > 0 {
			what = "Bluetooth devices with a name starting with " + strings.Join(c.Names, " or ")
		}
		return append(list, "Talk to one device you pick, over Bluetooth. You’re only shown "+what)
	}
	return append(list, "Talk to one device on your own network, at the address you type in. Never the internet, and never this machine")
}

//go:embed examples/pretend-slider.js
var sliderText string

//go:embed examples/pretend-gimbal.js
var gimbalText string

//go:embed examples/dji-rs.js
var djiText string

//go:embed examples/shark-nano.js
var sharkText string

// Examples are the plug-ins that come with Studio, to try and then add: two with nothing real behind them, and one each for a real gimbal and a real slider.
// The slider is also in the brief, for an AI to go by.
var Examples = []Draft{example(djiText), example(sharkText), example(sliderText), example(gimbalText)}

func example(code string) Draft {
	d := Draft{Code: code}
	if err := json.Unmarshal([]byte(atTheTop.FindStringSubmatch(code)[1]), &d.Plugin); err != nil {
		panic(err)
	}
	return d
}
