package moving

import (
	"slices"
	"testing"
)

func TestEveryWayAFolderIsSpelt(t *testing.T) {
	const from, to = `C:\Users\Sam\PiPrompter\takes\Projects\The Last Shot`, `C:\Users\Sam\Videos\GORILLAGEAR Studio\The Last Shot & more`
	for _, c := range []struct {
		what, in, out string
		kind          Kind
	}{
		{"as Windows writes it", `<FilePath>C:\Users\Sam\PiPrompter\takes\Projects\The Last Shot\1 Intro\a.mp4</FilePath>`,
			`<FilePath>C:\Users\Sam\Videos\GORILLAGEAR Studio\The Last Shot &amp; more\1 Intro\a.mp4</FilePath>`, XML},
		{"with the long-path beginning", `\\?\C:\Users\Sam\PiPrompter\takes\Projects\The Last Shot\a.wav`,
			`\\?\C:\Users\Sam\Videos\GORILLAGEAR Studio\The Last Shot & more\a.wav`, Plain},
		{"with the other slash and a small drive letter", `c:/users/sam/PiPrompter/takes/Projects/The Last Shot/a.wav`,
			`C:/Users/Sam/Videos/GORILLAGEAR Studio/The Last Shot & more/a.wav`, Plain},
		{"in an app's notes", `{"file": "C:\\Users\\Sam\\PiPrompter\\takes\\Projects\\The Last Shot\\Edit\\x.xml"}`,
			`{"file": "C:\\Users\\Sam\\Videos\\GORILLAGEAR Studio\\The Last Shot & more\\Edit\\x.xml"}`, JSON},
		{"as a timeline's address", `<pathurl>file://localhost/C:/Users/Sam/PiPrompter/takes/Projects/The%20Last%20Shot/1%20Intro/a%20b.mp4</pathurl>`,
			`<pathurl>file://localhost/C:/Users/Sam/Videos/GORILLAGEAR%20Studio/The%20Last%20Shot%20%26%20more/1%20Intro/a%20b.mp4</pathurl>`, XML},
		{"as an address with its colon written out", `<pathurl>file://localhost/C%3A/Users/Sam/PiPrompter/takes/Projects/The%20Last%20Shot/a.mp4</pathurl>`,
			`<pathurl>file://localhost/C%3A/Users/Sam/Videos/GORILLAGEAR%20Studio/The%20Last%20Shot%20%26%20more/a.mp4</pathurl>`, XML},
		{"the folder alone", `"C:\\Users\\Sam\\PiPrompter\\takes\\Projects\\The Last Shot"`, `"C:\\Users\\Sam\\Videos\\GORILLAGEAR Studio\\The Last Shot & more"`, JSON},
		{"another folder that begins the same", `C:\Users\Sam\PiPrompter\takes\Projects\The Last Shot 2\a.mp4`, `C:\Users\Sam\PiPrompter\takes\Projects\The Last Shot 2\a.mp4`, Plain},
		{"a folder somewhere else", `C:\Users\Sam\Music\song.wav`, `C:\Users\Sam\Music\song.wav`, Plain},
		{"twice on a line", `C:\Users\Sam\PiPrompter\takes\Projects\The Last Shot\a|C:\Users\Sam\PiPrompter\takes\Projects\The Last Shot\b`,
			`C:\Users\Sam\Videos\GORILLAGEAR Studio\The Last Shot & more\a|C:\Users\Sam\Videos\GORILLAGEAR Studio\The Last Shot & more\b`, Plain},
	} {
		got, n := Swap([]byte(c.in), from, to, c.kind)
		if string(got) != c.out {
			t.Errorf("%s:\n got %s\nwant %s", c.what, got, c.out)
		}
		if changed := c.in != c.out; changed != (n > 0) {
			t.Errorf("%s: it counted %d", c.what, n)
		}
	}
}

func TestAFolderOnAMacOrAPi(t *testing.T) {
	const from, to = "/home/pi/PiPrompter/takes/Projects/Café & bar", "/media/pi/Drive/GORILLAGEAR Studio/Café & bar"
	for _, c := range []struct {
		what, in, out string
		kind          Kind
	}{
		{"an address", `<pathurl>file://localhost/home/pi/PiPrompter/takes/Projects/Caf%C3%A9%20%26%20bar/a.mov</pathurl>`,
			`<pathurl>file://localhost/media/pi/Drive/GORILLAGEAR%20Studio/Caf%C3%A9%20%26%20bar/a.mov</pathurl>`, XML},
		{"an address with three slashes and & as XML writes it", `<pathurl>file:///home/pi/PiPrompter/takes/Projects/Caf%C3%A9%20&amp;%20bar/a.mov</pathurl>`,
			`<pathurl>file:///media/pi/Drive/GORILLAGEAR%20Studio/Caf%C3%A9%20%26%20bar/a.mov</pathurl>`, XML},
		{"plain in XML", `<f>/home/pi/PiPrompter/takes/Projects/Café &amp; bar/a.mov</f>`, `<f>/media/pi/Drive/GORILLAGEAR Studio/Café &amp; bar/a.mov</f>`, XML},
		{"notes that write other letters out", `{"a":"/home/pi/PiPrompter/takes/Projects/Caf\u00e9 & bar/x.wav"}`,
			`{"a":"/media/pi/Drive/GORILLAGEAR Studio/Caf\u00e9 & bar/x.wav"}`, JSON},
		{"notes with every slash escaped", `{"a":"\/home\/pi\/PiPrompter\/takes\/Projects\/Café & bar\/x.wav"}`,
			`{"a":"/media/pi/Drive/GORILLAGEAR Studio/Café & bar\/x.wav"}`, JSON},
	} {
		if got, _ := Swap([]byte(c.in), from, to, c.kind); string(got) != c.out {
			t.Errorf("%s:\n got %s\nwant %s", c.what, got, c.out)
		}
	}
}

func TestWhatAFilePointsAt(t *testing.T) {
	text := `<a>file://localhost/home/pi/takes/Projects/One/1%20Intro/a%20b.mov</a><b>/home/pi/takes/Projects/One/Edit/x &amp; y.xml</b>
<c>/home/pi/takes/Projects/One</c><d>/home/pi/takes/Projects/One two/no.mov</d><e>/home/pi/elsewhere/z.wav</e>`
	got := Mentions([]byte(text), "/home/pi/takes/Projects/One/", XML)
	if want := []string{"1 Intro/a b.mov", "Edit/x & y.xml", ""}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := Mentions([]byte(`{"f":"C:\\T\\P\\One\\a\\b.wav","g":"c:/t/p/one/c.wav"}`), `C:\T\P\One`, JSON); !slices.Equal(got, []string{"a/b.wav", "c.wav"}) {
		t.Errorf("%q", got)
	}
}

func TestAPathOnceItsFolderHasMoved(t *testing.T) {
	for _, c := range [][3]string{
		{`C:\T\P\One\Edit\a.prproj`, `C:\V\One\Edit\a.prproj`, "yes"},
		{`c:/t/p/one`, `C:\V\One`, "yes"},
		{`C:\T\P\One two\a.prproj`, `C:\T\P\One two\a.prproj`, ""},
		{`D:\other.prproj`, `D:\other.prproj`, ""},
		{``, ``, ""},
	} {
		if got, ok := Under(c[0], `C:\T\P\One`, `C:\V\One`); got != c[1] || ok != (c[2] != "") {
			t.Errorf("%s: %s %v", c[0], got, ok)
		}
	}
}
