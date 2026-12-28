package desktop

import "testing"

func TestWhichWindowIsThePage(t *testing.T) {
	const page = "GORILLAGEAR Studio"
	for title, is := range map[string][2]bool{ // a window of its own, and with browsers
		page: {true, true}, page + " - Google Chrome": {false, true}, page + " — Mozilla Firefox": {false, true},
		page + " and 3 more pages - Personal - Microsoft\u200b Edge": {false, true},
		page + " 0.26.0 · GitHub - Google Chrome":                    {false, false}, "How GORILLAGEAR Studio works": {false, false},
	} {
		if isPage(title, page, false) != is[0] || isPage(title, page, true) != is[1] {
			t.Error(title)
		}
	}
}
