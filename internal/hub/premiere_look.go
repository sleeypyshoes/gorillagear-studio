package hub

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
)

// Seeing the timeline. Only on the AI's own copy: where Premiere has no quick
// way to make a still, the program moves the timeline's in and out points for a
// moment, and the person's own timeline is never touched.

const (
	stillSide = 1280     // of a still's longer side, enough to read small words
	mostSides = 16384    // of a picture worth opening
	mostDots  = 80000000 // 8K, and a good bit over
)

func (a asker) premiereLook(ctx context.Context, args struct {
	Timeline string    `json:"timeline"`
	At       []float64 `json:"at"`
}) (any, error) {
	if len(args.At) == 0 || len(args.At) > mostPictures {
		return nil, mcp.Refusal(fmt.Sprintf("Ask for between 1 and %d moments.", mostPictures))
	}
	return a.change(ctx, args.Timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		for _, s := range args.At {
			if s < 0 || s >= t.Length {
				return nil, mcp.Refusal(fmt.Sprintf("The timeline is %.2f seconds long. Ask for moments inside it.", t.Length))
			}
		}
		out, seen := mcp.Pictures{}, []object{}
		for _, s := range args.At {
			raw, err := a.premiere.Still(ctx, at, s)
			if err != nil {
				return nil, premiereSays(err)
			}
			small, err := smaller(raw)
			if err != nil {
				return nil, mcp.Refusal("Premiere made a picture that couldn't be read.")
			}
			seen = append(seen, object{"at": s})
			out.Images = append(out.Images, mcp.Image{Name: fmt.Sprintf("At %.2f seconds", s), Type: "image/jpeg", Data: small})
		}
		out.Text = object{"timeline": t.ID, "pictures": seen}
		return out, nil
	})
}

// smaller makes a JPEG no bigger than an AI needs to see it by. Each dot is the
// average of the ones it stands for, so thin letters stay readable.
func smaller(raw []byte) ([]byte, error) {
	size, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if size.Width < 1 || size.Height < 1 || size.Width > mostSides || size.Height > mostSides || size.Width*size.Height > mostDots {
		return nil, fmt.Errorf("a picture of %d by %d", size.Width, size.Height)
	}
	from, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b := from.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > stillSide {
		w, h = max(1, w*stillSide/long), max(1, h*stillSide/long)
	}
	to := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		top, bottom := b.Min.Y+y*b.Dy()/h, b.Min.Y+(y+1)*b.Dy()/h
		for x := range w {
			left, right := b.Min.X+x*b.Dx()/w, b.Min.X+(x+1)*b.Dx()/w
			var red, green, blue, n uint64
			for j := top; j < bottom; j++ {
				for i := left; i < right; i++ {
					r, g, u, _ := from.At(i, j).RGBA()
					red, green, blue, n = red+uint64(r), green+uint64(g), blue+uint64(u), n+1
				}
			}
			to.SetRGBA(x, y, color.RGBA{uint8(red / n >> 8), uint8(green / n >> 8), uint8(blue / n >> 8), 255})
		}
	}
	var out bytes.Buffer
	err = jpeg.Encode(&out, to, &jpeg.Options{Quality: 82})
	return out.Bytes(), err
}
