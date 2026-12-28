package hub

import (
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const cueScript = `# The storm

Now the lights. **Whoa.** Was that thunder?

[camera: Wide] And back to where we started. Don’t move. Now the end.
`

func cueHub(t *testing.T, more map[string]string) (*Hub, string, *[]string) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	pretendApp(t, h, "multicam", map[string]string{"/api/lights": `{"lights":[],"looks":[{"id":"l1","name":"Calm"},{"id":"l2","name":"Storm"},{"id":"l3","name":"A [b]"}]}`})
	answers := map[string]string{"/light-marks": `{"looks":["Calm"]}`, "/scripts/download": cueScript, "/scripts": `{"projects":[],"scripts":[]}`,
		"/assist/do": `{"filename":"Storm.md","source":"saved","title":"Storm","before":"b.md"}`}
	for k, v := range more {
		answers[k] = v
		if v == "" {
			delete(answers, k)
		}
	}
	return h, key, pretendApp(t, h, "piprompter", answers)
}

func TestAnAISetsLightCuesBeforeARead(t *testing.T) {
	h, key, asked := cueHub(t, nil)
	said, ok := use(t, h, key, "light_cues", `{"filename":"Storm.md","cues":[{"before":"and back to WHERE","look":"l1","seconds":2.5},{"look":"calm"},{"before":"whoa was that","look":"Storm"},{"before":"Whoa","flash":true},{"before":"don't move","flash":true}]}`)
	if !ok {
		t.Fatal(said)
	}
	contains(t, "the answer", said, `"undo"`, "whoa was that thunder and", "[lights: Calm, 2.5 seconds]")
	contains(t, "the script", strings.Join(*asked, ""), `# The storm\n\n[lights: Calm] Now the lights. [lights: Storm] [flash] **Whoa.** Was that thunder?\n\n[camera: Wide] [lights: Calm, 2.5 seconds] And back to where we started. [flash] Don’t move. Now the end.\n`)
}

func TestLightCuesAreTakenOut(t *testing.T) {
	h, key, asked := cueHub(t, map[string]string{"/scripts/download": "[lights: Calm] One. [FLASH] Two [camera: 2] three."})
	if said, ok := use(t, h, key, "light_cues", `{"filename":"Storm.md","clear":true,"cues":[{"before":"three","look":"Storm"}]}`); !ok {
		t.Fatal(said)
	}
	contains(t, "only the lights' marks went", strings.Join(*asked, ""), `"One. Two [camera: 2] [lights: Storm] three."`)
}

func TestLightCuesThatCantBeSetChangeNothing(t *testing.T) {
	h, key, asked := cueHub(t, nil)
	for args, why := range map[string]string{
		`{"filename":"Storm.md"}`: "which cues",
		`{"filename":"Storm.md","cues":[{"before":"Now","look":"Calm"}]}`:                      "2 times",
		`{"filename":"Storm.md","cues":[{"before":"Wide","look":"Calm"}]}`:                     "isn't in the script",
		`{"filename":"Storm.md","cues":[{"before":"Whoa","look":"Red"}]}`:                      "no saved look",
		`{"filename":"Storm.md","cues":[{"before":"Whoa","look":"A [b]"}]}`:                    "bracket",
		`{"filename":"Storm.md","cues":[{"before":"Whoa","look":"Calm","seconds":90}]}`:        "60 seconds",
		`{"filename":"Storm.md","cues":[{"before":"Whoa","look":"Calm","flash":true}]}`:        "or a flash",
		`{"filename":"Storm.md","cues":[{"before":"Whoa","flash":true},{"before":"thunder"}]}`: "or a flash",
	} {
		if said, ok := use(t, h, key, "light_cues", args); ok || !strings.Contains(said, why) {
			t.Error(args, said)
		}
	}
	if len(*asked) != 0 {
		t.Error("the script was changed:", *asked)
	}
	h, key, asked = cueHub(t, map[string]string{"/light-marks": ""})
	if said, ok := use(t, h, key, "light_cues", `{"filename":"Storm.md","cues":[{"look":"Calm"}]}`); ok || !strings.Contains(said, "0.38.0") || len(*asked) != 0 {
		t.Error("an older PiPrompter would show the marks as words:", said, *asked)
	}
}
