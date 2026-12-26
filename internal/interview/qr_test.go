package interview

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

// The three pictures these sums are of were read back by a QR reader (OpenCV's) when they were made.
func TestQR(t *testing.T) {
	for text, want := range map[string]string{
		"https://192.168.1.20:8443/i/ABCDEFGHIJKLMNOPQRST":           "29 f171bb28cd12a775",
		"https://192.168.100.200:8443/i/" + strings.Repeat("Q7", 20): "33 0ecf3879109a8172",
		"https://" + strings.Repeat("abc.", 22) + "example/i":        "37 e7ca6d4fd4dc6b16",
	} {
		path, size, err := QR(text)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%d %.8x", size, sha256.Sum256([]byte(path))); got != want {
			t.Errorf("%s: %s, not %s", text, got, want)
		}
	}
	if _, _, err := QR(strings.Repeat("x", 107)); err == nil {
		t.Error("too long, but it was made")
	}
}
