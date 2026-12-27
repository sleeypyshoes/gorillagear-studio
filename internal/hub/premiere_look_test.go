package hub

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestAStillIsMadeSmaller(t *testing.T) {
	for _, c := range []struct{ w, h, wide, high int }{{3840, 2160, 1280, 720}, {1080, 1920, 720, 1280}, {640, 360, 640, 360}} {
		from := image.NewRGBA(image.Rect(0, 0, c.w, c.h))
		for y := range c.h {
			for x := range c.w {
				from.SetRGBA(x, y, color.RGBA{uint8(255 * (x * 2 / c.w)), 0, 200, 255}) // blue, then pink
			}
		}
		var raw bytes.Buffer
		if err := jpeg.Encode(&raw, from, nil); err != nil {
			t.Fatal(err)
		}
		small, err := smaller(raw.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		got, err := jpeg.Decode(bytes.NewReader(small))
		if err != nil || got.Bounds().Dx() != c.wide || got.Bounds().Dy() != c.high {
			t.Fatal(c, got.Bounds(), err)
		}
		left, _, _, _ := got.At(c.wide/4, c.high/2).RGBA()
		right, _, blue, _ := got.At(c.wide*3/4, c.high/2).RGBA()
		if left>>8 > 20 || right>>8 < 235 || blue>>8 < 180 {
			t.Error(c, "the colours moved", left>>8, right>>8, blue>>8)
		}
	}
	for _, bad := range []string{"", "not a picture", "\xff\xd8\xff"} {
		if _, err := smaller([]byte(bad)); err == nil {
			t.Errorf("%q passed for a picture", bad)
		}
	}
}
