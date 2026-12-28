package hub

import (
	"encoding/json"
	"slices"
)

// camerasColour is the part of a camera's state in Multicam that says how it
// films colour, and every setting beyond the main ones.
type camerasColour struct {
	Extra  []cameraSetting `json:"extra"`
	Colour json.RawMessage `json:"colour"` // from Multicam 0.39.0; null when the camera doesn't say
}

type cameraSetting struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Value    any      `json:"value"`
	Options  []any    `json:"options"`
	Min      *float64 `json:"min"`
	Max      *float64 `json:"max"`
	Step     *float64 `json:"step"`
	ReadOnly bool     `json:"readonly"`
	Hint     string   `json:"hint"`
}

// colourKeys are the settings an AI is always told about, as they decide how the picture looks.
var colourKeys = []struct{ key, name string }{{"kelvin", "white balance temperature"}, {"picture_profile", "picture profile"}, {"pp_gamma", "gamma"},
	{"pp_colour_mode", "colour mode"}, {"creative_look", "Creative Look"}, {"log_shooting", ""}, {"log_gamut", ""}, {"gamma_assist", ""}}

func (s cameraSetting) tell() object {
	v := object{"name": s.Label, "value": s.Value}
	if s.ReadOnly || s.Type == "text" {
		v["locked"] = true
		if s.Hint != "" {
			v["why"] = clean(s.Hint)
		}
		return v
	}
	if s.Hint != "" {
		v["note"] = clean(s.Hint)
	}
	if len(s.Options) > 0 {
		v["choices"] = s.Options
	}
	if s.Min != nil && s.Max != nil {
		v["from"], v["to"], v["in_steps_of"] = *s.Min, *s.Max, s.Step
	}
	return v
}

// logged is what Multicam says about log, and the viewing LUT that suits it. ok is false when it says nothing.
func (c camerasColour) logged() (log bool, says, lut string, ok bool) {
	var got *struct {
		Log  bool   `json:"log"`
		LUT  string `json:"lut"`
		Text string `json:"text"`
	}
	if json.Unmarshal(c.Colour, &got) != nil || got == nil {
		return false, "", "", false
	}
	return got.Log, got.Text, got.LUT, true
}

func (c camerasColour) tell(v object, all bool) {
	switch log, says, _, ok := c.logged(); {
	case ok:
		v["colour"] = object{"in_log": log, "says": says}
	case len(c.Colour) == 0:
		v["colour"] = "This Multicam is too old to say whether the camera is in log. 0.39.0 can."
	default:
		v["colour"] = "The camera doesn't say over this connection whether it is in log. Ask the person, or look at the camera's own menu."
	}
	settings, colours := object{}, object{}
	for _, s := range c.Extra {
		if s.Key == "" {
			continue
		}
		if all {
			settings[s.Key] = s.tell()
		} else if s.Value != nil {
			settings[s.Key] = s.Value
		}
	}
	missing := []string{}
	for _, k := range colourKeys {
		if i := slices.IndexFunc(c.Extra, func(s cameraSetting) bool { return s.Key == k.key }); i >= 0 {
			colours[k.key] = c.Extra[i].tell()
			delete(settings, k.key)
		} else if k.name != "" {
			missing = append(missing, k.name)
		}
	}
	v["colour_settings"], v["other_settings"] = colours, settings
	if len(missing) > 0 {
		v["not_offered_now"] = missing
	}
}
