package timeline

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"path/filepath"
	"strings"
)

// A sound-only edit as a file that a sound editor opens as a multitrack session: every part in order, each version of the sound on
// a track of its own, with the one in use heard and the rest muted.

// mixTrack is a track of that session.
type mixTrack struct {
	name  string
	on    bool
	clips []Clip
}

const inUse = "In use"

// mix puts the sound on tracks that are either heard or muted. When the parts don't all use the same version, the ones in use
// get a track of their own at the top, and every version is there in full below it, muted.
func (f Flat) mix() []mixTrack {
	var out []mixTrack
	var on []Clip
	mixed := false
	for _, t := range f.Tracks {
		if t.Kind != sound {
			continue
		}
		heard := 0
		for _, c := range t.Clips {
			if c.On {
				heard++
				c.kind, c.track = sound, inUse
				on = append(on, c)
			}
		}
		mixed = mixed || heard > 0 && heard < len(t.Clips)
		out = append(out, mixTrack{t.Name, heard > 0, t.Clips})
	}
	if !mixed {
		return out
	}
	var top []mixTrack
	for _, t := range tracks(on) {
		top = append(top, mixTrack{t.Name, true, t.Clips})
	}
	for i := range out {
		out[i].on = false
	}
	return append(top, out...)
}

// sampleRate is the one most of the sound has.
func (f Flat) sampleRate() int {
	count, best := map[int]int{}, 48000
	for _, t := range f.Tracks {
		for _, c := range t.Clips {
			if c.Rate > 0 {
				if count[c.Rate]++; count[c.Rate] > count[best] {
					best = c.Rate
				}
			}
		}
	}
	return best
}

// mark is what a part is called in the session, with why it is empty.
func (p FlatPart) mark() string {
	name := fmt.Sprintf("%d. %s", p.Number, p.Name)
	if p.Gap != "" {
		return p.Gap + ": " + name
	}
	return name
}

func quoted(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// Audition is the session as Adobe Audition's own multitrack file (.sesx), to be saved in folder. Its times are in samples. The
// layout is that of the sessions that come with Audition 2027.
func (f Flat) Audition(file, folder string) []byte {
	rate := f.sampleRate()
	samples := func(seconds float64) int64 { return int64(math.Round(seconds * float64(rate))) }
	var b bytes.Buffer
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	yes := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	channel := func(muted bool) {
		p(`<component componentID="Audition.Fader" id="trackFader" name="volume" powered="true"><parameter index="0" name="volume" parameterValue="1"/><parameter index="1" name="static gain" parameterValue="1"/></component>`)
		p(`<component componentID="Audition.Mute" id="trackMute" name="Mute" powered="true"><parameter index="0" parameterValue="0"/><parameter index="1" name="mute" parameterValue="%d"/></component>`, yes(muted))
		p(`<component componentID="Audition.StereoPanner" id="trackPan" name="StereoPanner" powered="true"><parameter index="0" name="Pan" parameterValue="0"/></component>`)
		p(`</trackAudioParameters><editParameter parameterIndex="0" slotIndex="4294967280"/>`)
	}
	files, order := map[string]int{}, []string{}
	p(`<?xml version="1.0" encoding="UTF-8" standalone="no" ?>`)
	p(`<!DOCTYPE sesx>`)
	p(`<sesx version="1.0">`)
	p(`<session appVersion="5.0" audioChannelType="stereo" bitDepth="32" duration="%d" sampleRate="%d">`, samples(f.Length), rate)
	p(`<name>%s</name>`, quoted(file))
	p(`<tracks>`)
	list := f.mix()
	for i, t := range list {
		p(`<audioTrack automationLaneOpenState="false" id="%d" index="%d" select="false" visible="true">`, 10001+i, i+1)
		p(`<trackParameters trackHeight="134" trackHue="-1.00"><name>%s</name></trackParameters>`, quoted(t.name))
		p(`<trackAudioParameters audioChannelType="stereo" automationMode="1" monitoring="false" recordArmed="false" solo="false" soloSafe="false"><trackOutput outputID="10000" type="trackID"/><trackInput inputID="1"/>`)
		channel(!t.on)
		for n, c := range t.clips {
			if _, had := files[c.Path]; !had {
				files[c.Path] = len(order)
				order = append(order, c.Path)
			}
			start, in, long := samples(c.Start), samples(c.In), samples(c.Start+c.Length)-samples(c.Start)
			p(`<audioClip clipAutoCrossfade="true" crossFadeHeadClipID="-1" crossFadeTailClipID="-1" endPoint="%d" fileID="%d" hue="-1" id="%d" lockedInTime="false" looped="false" name="%s" offline="false" select="false" sourceInPoint="%d" sourceOutPoint="%d" startPoint="%d" zOrder="%d">`,
				start+long, files[c.Path], n, quoted(c.Name), in, in+long, start, n)
			p(`<component componentID="Audition.Fader" id="clipGain" name="volume" powered="true"><parameter index="0" name="volume" parameterValue="1"/><parameter index="1" name="static gain" parameterValue="1"/></component>`)
			p(`<component componentID="Audition.Mute" id="clipMute" name="Mute" powered="true"><parameter index="0" parameterValue="0"/><parameter index="1" name="mute" parameterValue="0"/></component>`)
			p(`<component componentID="Audition.StereoPanner" id="clipPan" name="StereoPanner" powered="true"><parameter index="0" name="Pan" parameterValue="0"/></component>`)
			p(`<editParameter parameterIndex="0" slotIndex="4294967280"/>`)
			p(`</audioClip>`)
		}
		p(`</audioTrack>`)
	}
	p(`<masterTrack automationLaneOpenState="false" id="10000" index="%d" select="true" visible="true"><trackParameters trackHeight="134"><name>Mix</name></trackParameters>`, len(list)+1)
	p(`<trackAudioParameters audioChannelType="stereo" automationMode="1" monitoring="false" recordArmed="false" solo="false" soloSafe="true"><trackOutput outputID="1" type="hardwareOutput"/><trackInput inputID="-1"/>`)
	channel(false)
	p(`</masterTrack>`)
	p(`</tracks>`)
	p(`<sessionState ctiPosition="0" smpteStart="0"><selectionState selectionDuration="0" selectionStart="0"/><viewState horizontalViewDuration="%d" horizontalViewStart="0" trackControlsWidth="224" verticalScrollOffset="0"/><timeFormatState beatsPerBar="4" beatsPerMinute="120.00" customFrameRate="12" linkToDefaultTimeSettings="true" noteLength="4" subdivisions="16" timeCodeDropFrame="false" timeCodeFrameRate="30" timeCodeNTSC="false" timeFormat="timeFormatDecimal"/></sessionState>`, samples(f.Length))
	// The parts are its markers
	p(`<xmpMetadata><![CDATA[<?xpacket begin="%s" id="W5M0MpCehiHzreSzNTczkc9d"?>`, "\ufeff")
	p(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description rdf:about="" xmlns:xmpDM="http://ns.adobe.com/xmp/1.0/DynamicMedia/"><xmpDM:Tracks><rdf:Bag><rdf:li rdf:parseType="Resource"><xmpDM:trackName>CuePoint Markers</xmpDM:trackName><xmpDM:trackType>Cue</xmpDM:trackType><xmpDM:frameRate>f%d</xmpDM:frameRate><xmpDM:markers><rdf:Seq>`, rate)
	for _, part := range f.Parts {
		p(`<rdf:li rdf:parseType="Resource"><xmpDM:startTime>%d</xmpDM:startTime><xmpDM:duration>%d</xmpDM:duration><xmpDM:name>%s</xmpDM:name></rdf:li>`, samples(part.Start), samples(part.Length), quoted(part.mark()))
	}
	p(`</rdf:Seq></xmpDM:markers></rdf:li></rdf:Bag></xmpDM:Tracks></rdf:Description></rdf:RDF></x:xmpmeta><?xpacket end="w"?>]]></xmpMetadata>`)
	p(`<clipGroups/>`)
	p(`</session>`)
	p(`<files>`)
	for i, path := range order {
		relative := path
		if rel, err := filepath.Rel(folder, path); err == nil {
			relative = rel
		}
		p(`<file absolutePath="%s" id="%d" mediaHandler="AmioWav" relativePath="%s"/>`, quoted(path), i, quoted(relative))
	}
	p(`</files>`)
	p(`</sesx>`)
	return b.Bytes()
}

// Reaper is the same as a REAPER project (.rpp), whose times are in seconds.
func (f Flat) Reaper() []byte {
	var b bytes.Buffer
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	// Text goes in whichever quotes it doesn't have in it
	text := func(s string) string {
		s = strings.Join(strings.Fields(s), " ")
		for _, q := range []string{`"`, "'", "`"} {
			if !strings.Contains(s, q) {
				return q + s + q
			}
		}
		return "`" + strings.ReplaceAll(s, "`", "'") + "`"
	}
	p(`<REAPER_PROJECT 0.1 "7.0" 0`)
	p("  SAMPLERATE %d 1 0", f.sampleRate())
	for i, part := range f.Parts {
		p("  MARKER %d %.6f %s 0", i+1, part.Start, text(part.mark()))
	}
	for _, t := range f.mix() {
		muted := 1
		if t.on {
			muted = 0
		}
		p("  <TRACK")
		p("    NAME %s", text(t.name))
		p("    MUTESOLO %d 0 0", muted)
		for _, c := range t.clips {
			p("    <ITEM")
			p("      POSITION %.6f", c.Start)
			p("      LENGTH %.6f", c.Length)
			p("      LOOP 0")
			p("      NAME %s", text(c.Name))
			p("      SOFFS %.6f", c.In)
			p("      <SOURCE WAVE")
			p("        FILE %s", text(c.Path))
			p("      >")
			p("    >")
		}
		p("  >")
	}
	p(">")
	return b.Bytes()
}
