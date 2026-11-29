package imports

import (
	"strings"
	"unicode"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// minScore is how alike two names' words must be to match without asking.
const minScore = 0.6

// words is a name as a set of comparable words: lower case, punctuation
// gone, plurals made singular, and the "(Barbell)" other apps end names with
// read as the leading word the library starts them with.
func words(name string) map[string]bool {
	name = strings.ToLower(name)
	if i, j := strings.LastIndex(name, "("), strings.LastIndex(name, ")"); i >= 0 && j > i {
		name = name[i+1:j] + " " + name[:i] + name[j+1:]
	}
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(w) >= 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = w[:len(w)-1]
		}
		out[w] = true
	}
	return out
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	both := 0
	for w := range a {
		if b[w] {
			both++
		}
	}
	return float64(both) / float64(len(a)+len(b)-both)
}

// matcher finds the exercise a name from another app stands for.
type matcher struct {
	byID   map[string]domain.Exercise
	byName map[string]domain.Exercise // lower-case names
	all    []domain.Exercise
	keys   [][]map[string]bool // per exercise: its name's words, and without its " - Medium Grip" qualifier
	saved  map[string]string   // name → exercise id, from earlier imports
}

func newMatcher(list []domain.Exercise, saved map[string]string) *matcher {
	m := &matcher{byID: map[string]domain.Exercise{}, byName: map[string]domain.Exercise{}, all: list, saved: saved}
	for _, e := range list {
		m.byID[e.ID] = e
		if _, dup := m.byName[strings.ToLower(e.Name)]; !dup || e.Custom {
			m.byName[strings.ToLower(e.Name)] = e // one's own exercise wins over the library's
		}
		base, _, _ := strings.Cut(e.Name, " - ")
		m.keys = append(m.keys, []map[string]bool{words(e.Name), words(base)})
	}
	return m
}

// match is the exercise name stands for: the one picked last import, the one
// with that name, else the one whose words are most alike; false for none.
func (m *matcher) match(name string) (domain.Exercise, bool) {
	if e, ok := m.byID[m.saved[name]]; ok {
		return e, true
	}
	if e, ok := m.byName[strings.ToLower(strings.TrimSpace(name))]; ok {
		return e, true
	}
	key := words(name)
	best, bestScore := -1, 0.0
	for i, ks := range m.keys {
		score := max(jaccard(key, ks[0]), jaccard(key, ks[1]))
		if score < minScore {
			continue
		}
		if best < 0 || score > bestScore || (score == bestScore && len(m.all[i].Name) < len(m.all[best].Name)) {
			best, bestScore = i, score
		}
	}
	if best < 0 {
		return domain.Exercise{}, false
	}
	return m.all[best], true
}

// guessKind is the kind of a new exercise, from the values its sets have.
func guessKind(sets []domain.WorkoutSet) domain.Kind {
	var weight, reps, duration, distance bool
	for _, s := range sets {
		weight = weight || s.WeightG != nil
		reps = reps || s.Reps != nil
		duration = duration || s.DurationS != nil
		distance = distance || s.DistanceM != nil
	}
	switch {
	case distance:
		return domain.KindDistanceDuration
	case weight:
		return domain.KindWeightReps
	case reps:
		return domain.KindRepsOnly
	case duration:
		return domain.KindDuration
	}
	return domain.KindWeightReps
}

// shortcut: a few keywords guess a new exercise's muscle (one is required);
// the user fixes the odd one on the exercise. Grow the list if guesses miss.
var muscleWords = []struct{ word, muscle string }{
	{"bench", "chest"}, {"chest", "chest"}, {"fly", "chest"}, {"push up", "chest"}, {"dip", "triceps"},
	{"tricep", "triceps"}, {"pushdown", "triceps"}, {"skull", "triceps"}, {"curl", "biceps"},
	{"squat", "quadriceps"}, {"leg press", "quadriceps"}, {"lunge", "quadriceps"}, {"leg extension", "quadriceps"},
	{"leg curl", "hamstrings"}, {"deadlift", "hamstrings"}, {"hip thrust", "glutes"}, {"glute", "glutes"},
	{"calf", "calves"}, {"row", "middle_back"}, {"pull", "lats"}, {"chin", "lats"}, {"lat", "lats"},
	{"shrug", "traps"}, {"shoulder", "shoulders"}, {"overhead", "shoulders"}, {"lateral", "shoulders"},
	{"crunch", "abdominals"}, {"plank", "abdominals"}, {"sit up", "abdominals"}, {"ab ", "abdominals"},
	{"run", "quadriceps"}, {"bike", "quadriceps"}, {"cycl", "quadriceps"},
}

func guessMuscle(name string) string {
	n := strings.ToLower(name) + " "
	for _, w := range muscleWords {
		if strings.Contains(n, w.word) {
			return w.muscle
		}
	}
	return "abdominals"
}

// guessEquipment reads the "(Dumbbell)" other apps end names with.
func guessEquipment(name string) string {
	n := strings.ToLower(name)
	for _, e := range []struct{ word, equipment string }{
		{"barbell", "barbell"}, {"dumbbell", "dumbbell"}, {"kettlebell", "kettlebells"}, {"machine", "machine"},
		{"cable", "cable"}, {"ez bar", "ez_curl_bar"}, {"band", "bands"}, {"bodyweight", "body_only"},
	} {
		if strings.Contains(n, e.word) {
			return e.equipment
		}
	}
	return "other"
}
