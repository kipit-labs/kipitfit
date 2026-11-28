// Package ogimage draws the link preview card of a public workout: its title,
// owner, figures and first exercises on a 1200×630 PNG.
package ogimage

import (
	"bytes"
	"image/color"
	"slices"
	"strings"

	"github.com/fogleman/gg"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

const (
	Width  = 1200
	Height = 630

	pad    = 72
	accent = 16 // the teal band on the left
)

var (
	background = color.RGBA{0xfa, 0xfa, 0xf9, 0xff}
	teal       = color.RGBA{0x3d, 0xd6, 0xb0, 0xff} // kipitfit's colour
	tealInk    = color.RGBA{0x0f, 0x8a, 0x6c, 0xff} // teal dark enough for text
	ink        = color.RGBA{0x17, 0x17, 0x17, 0xff}
	muted      = color.RGBA{0x6b, 0x6b, 0x6b, 0xff}

	regular = mustParse(goregular.TTF)
	bold    = mustParse(gobold.TTF)
)

func mustParse(ttf []byte) *truetype.Font {
	f, err := truetype.Parse(ttf)
	if err != nil {
		panic(err)
	}
	return f
}

func face(f *truetype.Font, size float64) font.Face {
	return truetype.NewFace(f, &truetype.Options{Size: size, DPI: 72, Hinting: font.HintingFull})
}

// Renderer draws workout cards.
type Renderer struct{}

var _ domain.CardRenderer = Renderer{}

func (Renderer) RenderCard(c domain.WorkoutCard) ([]byte, error) {
	c.Title, c.Byline = drawable(c.Title), drawable(c.Byline)
	c.Facts, c.Exercises = slices.Clone(c.Facts), slices.Clone(c.Exercises) // the caller's stay as they were
	for i := range c.Facts {
		c.Facts[i].Value = drawable(c.Facts[i].Value)
	}
	for i := range c.Exercises {
		c.Exercises[i] = drawable(c.Exercises[i])
	}
	dc := gg.NewContext(Width, Height)
	dc.SetColor(background)
	dc.Clear()
	dc.SetColor(teal)
	dc.DrawRectangle(0, 0, accent, Height)
	dc.Fill()

	left := float64(pad + accent)
	maxW := float64(Width) - left - pad
	y := float64(pad) + 26
	dc.SetFontFace(face(bold, 28))
	dc.SetColor(tealInk)
	dc.DrawString("kipitfit", left, y)

	dc.SetFontFace(face(bold, 60))
	dc.SetColor(ink)
	y += 24
	for _, l := range fit(dc, c.Title, maxW, 2) {
		y += 70
		dc.DrawString(l, left, y)
	}
	dc.SetFontFace(face(regular, 30))
	dc.SetColor(muted)
	y += 54
	dc.DrawString(ellipsize(dc, c.Byline, maxW), left, y)

	dc.SetFontFace(face(regular, 28))
	dc.SetColor(ink)
	y += 22
	factsTop := float64(Height - pad - 58 - 40) // the last baseline clear of the figures
	for _, e := range c.Exercises {
		if y += 40; y > factsTop {
			break
		}
		dc.DrawString(ellipsize(dc, e, maxW), left, y)
	}

	// The figures along the bottom, one column each.
	if n := len(c.Facts); n > 0 {
		colW := maxW / float64(n)
		for i, f := range c.Facts {
			x := left + float64(i)*colW
			dc.SetFontFace(face(regular, 24))
			dc.SetColor(muted)
			dc.DrawString(f.Label, x, Height-pad-58)
			dc.SetFontFace(face(bold, 44))
			dc.SetColor(ink)
			dc.DrawString(ellipsize(dc, f.Value, colW-16), x, Height-pad)
		}
	}

	var buf bytes.Buffer
	if err := dc.EncodePNG(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// fit wraps s to at most lines lines of width w, the last cut with an ellipsis.
func fit(dc *gg.Context, s string, w float64, lines int) []string {
	out := dc.WordWrap(strings.TrimSpace(s), w)
	if len(out) > lines {
		out = append(out[:lines-1], ellipsize(dc, strings.Join(out[lines-1:], " ")+"…", w))
	}
	for i := range out {
		out[i] = ellipsize(dc, out[i], w) // a single word wider than the card
	}
	return out
}

// ellipsize cuts s until it fits w, ending it with "…".
func ellipsize(dc *gg.Context, s string, w float64) string {
	if sw, _ := dc.MeasureString(s); sw <= w {
		return s
	}
	r := []rune(strings.TrimSuffix(s, "…"))
	for len(r) > 0 {
		if sw, _ := dc.MeasureString(string(r) + "…"); sw <= w {
			break
		}
		r = r[:len(r)-1]
	}
	return strings.TrimSpace(string(r)) + "…"
}

// The Go fonts lack the narrow no-break space French groups thousands with.
var narrowSpace = strings.NewReplacer("\u202f", " ")

// drawable is s with the characters the fonts lack swapped for ones they have.
func drawable(s string) string { return narrowSpace.Replace(s) }
