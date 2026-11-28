package domain

// WorkoutCard is the link preview of a public workout, worded in its owner's
// language and unit.
type WorkoutCard struct {
	Title string
	// Byline is who and when: "Ana · Fri, Nov 20, 2026".
	Byline string
	// Summary is the byline and main figures on one line, for the link's
	// description: "Ana · Fri, Nov 20, 2026 · 1:05:00 · 1,000 kg · 2 sets".
	Summary string
	Facts   []Fact
	// Exercises are the first exercises with their set count, then how many more.
	Exercises []string
}

// Fact is one figure of a card: "Volume", "1,000 kg".
type Fact struct{ Label, Value string }

// CardRenderer draws a workout card as a 1200×630 PNG, the size Open Graph
// and X cards expect.
type CardRenderer interface {
	RenderCard(c WorkoutCard) ([]byte, error)
}
