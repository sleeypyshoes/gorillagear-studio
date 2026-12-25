package plugins

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"
)

// guard goes in front of every script in a plug-in page. WebRTC can reach the
// internet and no content policy stops it, so it is taken away first.
const guard = `for(const k of["RTCPeerConnection","webkitRTCPeerConnection","mozRTCPeerConnection"])Object.defineProperty(self,k,{value:undefined,writable:false,configurable:false});`

var (
	script   = regexp.MustCompile(`(?is)(<script\b([^>]*)>)(.*?)(</script\s*>)`)
	dataType = regexp.MustCompile(`(?i)\btype\s*=\s*["']?\s*(application/json|text/plain|text/template)`)
)

// Frame gives the page as it must be served, and its content policy.
//
// The policy names each script by its checksum, and each checksum includes the
// guard. So a script can't run without the guard, even in another frame the
// page makes for itself. If this and the browser ever read the page
// differently, the script doesn't run at all.
func Frame(html string) (page, policy string) {
	sums := []string{}
	html = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(html)
	page = script.ReplaceAllStringFunc(html, func(found string) string {
		m := script.FindStringSubmatch(found)
		if dataType.MatchString(m[2]) {
			return found
		}
		code := guard + "\n" + m[3]
		sum := sha256.Sum256([]byte(code))
		sums = append(sums, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
		return m[1] + code + m[4]
	})
	if len(sums) == 0 {
		sums = []string{"'none'"}
	}
	return page, "sandbox allow-scripts; default-src 'none'; script-src " + strings.Join(sums, " ") +
		"; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"
}
