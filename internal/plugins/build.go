package plugins

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/kit"
)

// Draft is a plug-in that hasn't been added yet.
type Draft struct {
	Plugin
	HTML string `json:"-"`
	Code string `json:"-"` // for kit
}

const maxAnswer = 1 << 20

// App is what a plug-in maker needs to know about one app.
type App struct {
	Name string
	// Can lists what a plug-in may use, in the words people see.
	Can map[string]string
	// Samples are made-up messages, played to a plug-in in the preview. Each
	// app will supply its own in time.
	Samples []Sample
}

type Sample struct {
	Needs string         `json:"-"`
	After int            `json:"after"` // milliseconds since the one before
	Event string         `json:"event"`
	Data  map[string]any `json:"data"`
}

// Apps are the ones a plug-in can be made for.
var Apps = map[string]App{
	"multicam": {"Multicam", map[string]string{
		"take.log": "Know when recording starts and stops, and which camera is live",
	}, []Sample{
		{"take.log", 600, "take.started", map[string]any{"take": "Take 1", "elapsed_ms": 0, "cameras": []string{"Wide", "Close", "Top"}}},
		{"take.log", 2500, "camera.live", map[string]any{"camera": "Close", "elapsed_ms": 2500}},
		{"take.log", 2500, "camera.live", map[string]any{"camera": "Top", "elapsed_ms": 5000}},
		{"take.log", 2500, "camera.live", map[string]any{"camera": "Wide", "elapsed_ms": 7500}},
		{"take.log", 4000, "take.ended", map[string]any{"take": "Take 1", "elapsed_ms": 11500}},
	}},
	"piprompter": {"PiPrompter", map[string]string{
		"captions": "See the words you say, as you say them",
		"session":  "Know when prompting starts and stops",
	}, []Sample{
		{"session", 600, "session.started", map[string]any{"name": "Made-up script"}},
		{"captions", 900, "caption", map[string]any{"text": "Hello and welcome back."}},
		{"captions", 2200, "caption", map[string]any{"text": "Today I'm looking at three camera bags."}},
		{"captions", 2600, "caption", map[string]any{"text": "Let's start with the smallest one."}},
		{"session", 2600, "session.ended", map[string]any{"name": "Made-up script"}},
	}},
	"anysync": {"AnySync", map[string]string{
		"shoot.sync": "Know how a sync is getting on",
	}, []Sample{
		{"shoot.sync", 600, "sync.progress", map[string]any{"progress": 0.2}},
		{"shoot.sync", 1500, "sync.progress", map[string]any{"progress": 0.6}},
		{"shoot.sync", 1500, "sync.progress", map[string]any{"progress": 1.0}},
		{"shoot.sync", 800, "sync.finished", map[string]any{"result": "ready", "notes": []string{}}},
	}},
}

func (p Plugin) can(use string) (string, bool) {
	for _, id := range p.For {
		if words, ok := Apps[id].Can[use]; ok {
			return words, true
		}
	}
	return "", false
}

// WantList is what it asks for, in the words people see.
func (p Plugin) WantList() []string {
	list := []string{}
	for _, use := range slices.Sorted(maps.Keys(p.Uses)) {
		words, _ := p.can(use)
		list = append(list, words)
	}
	if p.Kit != nil {
		list = append(list, p.Kit.wants()...)
	}
	return list
}

// Check says what is wrong, in words that make sense to a person and an AI.
func (p Plugin) Check() error {
	switch {
	case p.Kind != "plugin":
		return errors.New(`"kind" must be "plugin"`)
	case p.Type != "page" && p.Type != "pack" && p.Type != "kit":
		return errors.New(`"type" must be "page", "pack" or "kit"`)
	case p.Suite != 1:
		return errors.New(`"suite" must be 1`)
	case !idRule.MatchString(p.ID):
		return errors.New(`"id" must look like mine.take-clock, in small letters, numbers and dashes`)
	case strings.TrimSpace(p.Name) == "" || len(p.Name) > 60:
		return errors.New(`"name" is missing or longer than 60 letters`)
	case len(p.What) > 200:
		return errors.New(`"what" is longer than 200 letters`)
	case len(p.For) == 0:
		return errors.New(`it doesn't say which app it's for, in "for"`)
	case p.Type == "pack" && len(p.Pack) == 0:
		return errors.New(`a pack needs its settings under "pack"`)
	case (p.Type == "kit") != (p.Kit != nil):
		return errors.New(`"kit" and "type": "kit" go together`)
	}
	if p.Kit != nil {
		if len(p.For) != 1 || p.For[0] != "multicam" || len(p.Uses) > 0 {
			return errors.New(`a kit plug-in has "for": ["multicam"] and no "uses"`)
		}
		return p.Kit.check()
	}
	for _, id := range p.For {
		if _, ok := Apps[id]; !ok {
			return fmt.Errorf(`"for" names an app that isn't in the suite: %q`, id)
		}
	}
	for use := range p.Uses {
		if _, ok := p.can(use); !ok {
			return fmt.Errorf(`"uses" asks for something the app can't give: %q`, use)
		}
	}
	return nil
}

var (
	whole    = regexp.MustCompile(`(?is)<!doctype html.*?</html\s*>`)
	manifest = regexp.MustCompile(`(?is)<script\b[^>]*\bid\s*=\s*["']suite-app["'][^>]*>(.*?)</script\s*>`)
	atTheTop = regexp.MustCompile(`(?s)/\*\s*suite-app\s*(\{.*?\})\s*\*/`)
	fenced   = regexp.MustCompile("(?s)```[a-zA-Z]*[ \t]*\r?\n(.*?)```")
	handler  = regexp.MustCompile(`(?i)<[a-z][^<>]*\son[a-z]+\s*=\s*["']`)
	outside  = regexp.MustCompile(`(?i)(<(?:script|img|iframe|audio|video|source|embed)\b[^>]*\bsrc|<(?:link|object)\b[^>]*\b(?:href|data))\s*=\s*["']?\s*(https?:)?//|@import|url\(\s*["']?\s*(https?:)?//`)
)

// ErrNone is an answer with no plug-in in it, such as one saying the idea isn't
// possible.
var ErrNone = errors.New("there's no plug-in in it. It needs one complete HTML file, one JSON block for a pack, or one block of code for kit")

func checkPage(html string) error {
	if handler.MatchString(html) {
		return errors.New("it uses attributes like onclick, which don't work here. Use addEventListener in the script instead")
	}
	if outside.MatchString(html) {
		return errors.New("the page loads something from the internet. Everything has to be inside the one file")
	}
	return nil
}

// Read finds the plug-in in an AI's whole answer and ignores the chat around
// it. app is the one the person picked.
func Read(answer, app string) (Draft, error) {
	var d Draft
	if len(answer) > maxAnswer {
		return d, errors.New("it's larger than 1 MB")
	}
	if html := whole.FindString(answer); html != "" {
		m := manifest.FindStringSubmatch(html)
		if m == nil {
			return d, errors.New(`the page has no manifest in <script type="application/json" id="suite-app">`)
		}
		if json.Unmarshal([]byte(m[1]), &d.Plugin) != nil {
			return d, errors.New("the manifest inside the page isn't valid JSON")
		}
		if d.Type != "page" {
			return d, errors.New(`a web page must have "type": "page"`)
		}
		if err := checkPage(html); err != nil {
			return d, err
		}
		d.HTML = html
	} else if code, note := kitCode(answer); code != "" {
		if json.Unmarshal([]byte(note), &d.Plugin) != nil {
			return d, errors.New("the manifest at the top of the code isn't valid JSON")
		}
		if d.Type != "kit" {
			return d, errors.New(`code for controlling kit must have "type": "kit"`)
		}
		if err := kit.Check(code); err != nil {
			return d, err
		}
		d.Code = code
	} else {
		text := strings.TrimSpace(answer)
		for _, block := range fenced.FindAllStringSubmatch(answer, -1) {
			if strings.Contains(block[1], `"plugin"`) {
				text = strings.TrimSpace(block[1])
			}
		}
		if !strings.HasPrefix(text, "{") {
			return d, ErrNone
		}
		if json.Unmarshal([]byte(text), &d.Plugin) != nil {
			return d, errors.New("the JSON block isn't valid")
		}
		if d.Type == "page" {
			return d, errors.New("only the manifest is there. The complete HTML file is missing")
		}
	}
	// Whoever the AI says made it, this one is the person's own.
	_, name, dotted := strings.Cut(d.ID, ".")
	if !dotted {
		name = d.ID
	}
	d.ID, d.By = "mine."+name, ""
	if err := d.Check(); err != nil {
		return d, err
	}
	if !slices.Contains(d.For, app) {
		return d, fmt.Errorf(`it's for a different app. "for" must include %q`, app)
	}
	return d, nil
}

// kitCode finds code for controlling kit in an answer, and the manifest in the comment at its top.
func kitCode(answer string) (code, note string) {
	for _, block := range append([][]string{{"", answer}}, fenced.FindAllStringSubmatch(answer, -1)...) {
		// The last one wins: a block in the answer, or the whole answer if it is only the code
		if m := atTheTop.FindStringSubmatch(block[1]); m != nil && (code == "" || block[0] != "") {
			code, note = strings.TrimSpace(block[1])+"\n", m[1]
		}
	}
	return code, note
}

// Play is what the preview sends a draft: only what it asked for.
func (d Draft) Play() []Sample {
	list := []Sample{{Event: "hello", Data: map[string]any{"app": d.For[0], "recording": false}}}
	for _, id := range d.For {
		wait := 0
		for _, s := range Apps[id].Samples {
			wait += s.After
			if _, asked := d.Uses[s.Needs]; asked {
				s.After, wait = wait, 0
				list = append(list, s)
			}
		}
	}
	return list
}

//go:embed brief.md
var briefText string

//go:embed kit.md
var kitText string

const answerInChat = `Send exactly one code block, and nothing I need to edit.`

// For an agent that works with files on this machine.
const answerInFiles = "Save it on this machine, in a new folder inside `{{folder}}`. Name the new folder after the plug-in's id, such as `mine.short-name`. Save the manifest there as `suite-app.json` and, for a page, the page as `index.html`, or for kit the code as `kit.js`. Don't change anything else in that folder or the ones around it. GORILLAGEAR Studio finds it by itself, and I'll switch it on there."

const (
	brieflyNot = "- It can't control anything. It only shows what {{name}} tells it, so it can't start a recording, change camera or move a light.\n\n" +
		"If what I asked for needs either of those, don't make a plug-in. Tell me in one or two sentences what isn't possible."
	brieflyKit = "- A page can't control anything. It only shows what {{name}} tells it. To control a camera, a light, a slider or any other device, make a **kit** instead: see the end.\n\n" +
		"If what I asked for needs the internet, don't make a plug-in. Tell me in one or two sentences what isn't possible."
)

// Brief is what the person gives an AI. With a folder, it is for an agent that
// saves the files itself, and otherwise for a chat.
func Brief(app, want, folder string) (string, error) {
	a, ok := Apps[app]
	if !ok {
		return "", errors.New("no such app")
	}
	var can strings.Builder
	for _, use := range slices.Sorted(maps.Keys(a.Can)) {
		fmt.Fprintf(&can, "- `%s`: %s. It sends:\n", use, a.Can[use])
		seen := map[string]bool{}
		for _, s := range a.Samples {
			if s.Needs == use && !seen[s.Event] {
				seen[s.Event] = true
				line, _ := json.Marshal(map[string]any{"suite": 1, "event": s.Event, "data": s.Data})
				fmt.Fprintf(&can, "  - `%s`\n", line)
			}
		}
	}
	first := slices.Sorted(maps.Keys(a.Can))[0]
	control, kitRules := brieflyNot, ""
	if app == "multicam" {
		control, kitRules = brieflyKit, strings.NewReplacer("{{example}}", strings.TrimSpace(Examples[0].Code)).Replace(kitText)
	}
	how := answerInChat
	if folder != "" {
		how = strings.ReplaceAll(answerInFiles, "{{folder}}", folder)
	}
	// These two go in first, because they have places to fill in too
	brief := strings.NewReplacer("{{control}}", control, "{{kit}}", kitRules).Replace(briefText)
	return strings.NewReplacer("{{how}}", how, "{{want}}", strings.TrimSpace(want), "{{app}}", app, "{{name}}", a.Name, "{{can}}", can.String(), "{{use}}", first).Replace(brief), nil
}

// Fix is what the person copies back when an answer won't work.
func Fix(problem error) string {
	return "The hub couldn't use that plug-in: " + problem.Error() + ". Please fix it and send the whole plug-in again as one code block, following the same rules."
}
