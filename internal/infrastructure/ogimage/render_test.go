package ogimage

import (
	"bytes"
	"image/png"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// A card is a 1200×630 PNG, even for a title too long to fit.
func TestRenderCard(t *testing.T) {
	for name, c := range map[string]domain.WorkoutCard{
		"full": {Title: "Push day", Byline: "Ana · Fri, Nov 20, 2026",
			Facts:     []domain.Fact{{Label: "Duration", Value: "1:05:00"}, {Label: "Volume", Value: "12,500 kg"}, {Label: "Sets", Value: "18"}, {Label: "Records", Value: "3"}},
			Exercises: []string{"Bench Press · 4 sets", "Overhead Press · 3 sets", "Dips · 3 sets", "+2 more exercises"}},
		"long title": {Title: strings.Repeat("Très longue séance ", 20), Byline: "Zoé · ven. 20 nov. 2026"},
		"empty":      {},
	} {
		b, err := Renderer{}.RenderCard(c)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if s := img.Bounds().Size(); s.X != Width || s.Y != Height {
			t.Errorf("%s: %v", name, s)
		}
	}
}

// Every character of a French card has a glyph: no box where the fonts lack one.
func TestCardGlyphs(t *testing.T) {
	for _, s := range []string{"2 204,5 lb", "Durée · Séries", "ven. 27 nov. 2026", "+2 autres exercices…"} {
		for _, r := range drawable(s) {
			if regular.Index(r) == 0 || bold.Index(r) == 0 {
				t.Errorf("%q: no glyph for %U", s, r)
			}
		}
	}
}
