package hub

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
)

const twoTimelines = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE xmeml>
<xmeml version="4"><project><name>Facts</name><children>
<bin><name>01 Take</name><children>
<sequence id="a"><name>Facts - Auto cut</name><duration>1361</duration><rate><timebase>25</timebase><ntsc>FALSE</ntsc></rate></sequence>
<bin><name>More</name><children><sequence id="b"><name>Facts - Everything in sync</name><duration>1651</duration><rate><timebase>25</timebase><ntsc>FALSE</ntsc></rate>
<media><video><track><clipitem><sequence id="c"><name>Inside</name><duration>25</duration><rate><timebase>25</timebase></rate></sequence></clipitem></track></video></media></sequence></children></bin>
</children></bin></children></project></xmeml>`

// An edit that the person brought in with File, Import is found, so it isn't brought in twice.
func TestAnEditImportedByHand(t *testing.T) {
	xml := filepath.Join(t.TempDir(), "Facts.xml")
	if err := os.WriteFile(xml, []byte(twoTimelines), 0o600); err != nil {
		t.Fatal(err)
	}
	cut, all := premiere.Timeline{ID: "1", Name: "Facts - Auto cut", Length: 54.44}, premiere.Timeline{ID: "2", Name: "Facts - Everything in sync", Length: 66.04}
	other := premiere.Timeline{ID: "3", Name: "Facts - Auto cut Copy", Length: 54.44}
	if got := importedAlready([]premiere.Timeline{other, all, cut}, xml); len(got) != 2 || got[0].ID != "1" || got[1].ID != "2" {
		t.Error("both of them, and no other:", got)
	}
	longer := cut
	longer.Length = 90
	for what, open := range map[string][]premiere.Timeline{"nothing": nil, "one of two": {cut, other}, "another edit by that name": {longer, all}} {
		if got := importedAlready(open, xml); got != nil {
			t.Error(what, "passed for the edit:", got)
		}
	}
}

// An empty project mustn't look like the result.
func TestAnEditThatPremiereRefuses(t *testing.T) {
	err := notIn(premiere.Failed("Premiere returned false"), "Facts.prproj", `C:\Facts\Edit\Facts.xml`, true, true)
	for _, want := range []string{"“Facts” is open in Premiere, but it’s empty", `File, Import, and pick C:\Facts\Edit\Facts.xml`, "call premiere_open_edit again", "Premiere returned false"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q isn't in: %s", want, err)
		}
	}
	page := notIn(premiere.Failed("Premiere returned false"), "Facts.prproj", "Facts.xml", false, false).Error()
	if strings.Contains(page, "empty") || strings.Contains(page, "premiere_open_edit") || !strings.Contains(page, "press the button here again") {
		t.Error("for the person:", page)
	}
	quiet := premiere.Failed("timed out after 30000ms")
	if got := notIn(quiet, "Facts.prproj", "Facts.xml", true, true); got != error(quiet) {
		t.Error("it isn't known what Premiere did:", got)
	}
}

// The lock names the change that caused it.
func TestWhatLockedEditing(t *testing.T) {
	at := time.Date(2026, 12, 29, 15, 12, 0, 0, time.Local)
	err := premiereSays(premiere.Locked{Fault: &premiere.Fault{Tool: "import_fcp_xml", Said: "It stopped.", At: at}})
	if !strings.Contains(err.Error(), "bringing an edit in, at 15:12 on 29 December. Premiere said: It stopped. It may") || !strings.Contains(err.Error(), "premiere_carry_on") {
		t.Error(err)
	}
	if err := premiereSays(premiere.Locked{}); !strings.Contains(err.Error(), "isn't known which") {
		t.Error(err)
	}
	if got := faultSays(&premiere.Fault{Tool: "some_new_tool", At: at}); !strings.Contains(got, "some new tool") || !strings.Contains(got, "never answered") {
		t.Error(got)
	}
	if !errors.Is(premiere.Locked{}, premiere.ErrLocked) {
		t.Error("the page wouldn't know it")
	}
}
