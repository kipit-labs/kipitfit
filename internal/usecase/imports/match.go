package imports

import (
	"maps"
	"slices"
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

// What a lift is done with says less than what it is. A shared one counts
// half ("Romanian Deadlift (Barbell)" is the Romanian deadlift, not the
// barbell one); a different one counts in full against (a dumbbell press is
// not a barbell one). "Machine" says little either way.
var (
	equipmentWords = map[string]bool{"barbell": true, "dumbbell": true, "cable": true, "kettlebell": true, "band": true}
	softWords      = map[string]bool{"machine": true, "bodyweight": true}
)

func weight(w string, shared bool) float64 {
	if softWords[w] || shared && equipmentWords[w] {
		return 0.5
	}
	return 1
}

// jaccard is how alike two word sets are, 0 to 1, words weighted.
func jaccard(a, b map[string]bool) float64 {
	var both, all float64
	for w := range a {
		all += weight(w, b[w])
		if b[w] {
			both += weight(w, true)
		}
	}
	for w := range b {
		if !a[w] {
			all += weight(w, false)
		}
	}
	if all == 0 {
		return 0
	}
	return both / all
}

// variants are a name's word sets: all its words, and without its " - V
// Grip" qualifier but with any equipment it names.
func variants(name string) []map[string]bool {
	all := words(name)
	before, after, cut := strings.Cut(name, " - ")
	if !cut {
		return []map[string]bool{all}
	}
	if i := strings.LastIndex(after, "("); i >= 0 {
		before += " " + after[i:]
	}
	base := words(before)
	for w := range all {
		if equipmentWords[w] {
			base[w] = true
		}
	}
	return []map[string]bool{all, base}
}

// joined is a word set as one string, so "Pull Up" and "Pullups" meet.
func joined(ws map[string]bool) string {
	return strings.Join(slices.Sorted(maps.Keys(ws)), "")
}

// matcher finds the exercise a name from another app stands for.
type matcher struct {
	byID   map[string]domain.Exercise
	byName map[string]domain.Exercise // lower-case names
	joined map[string]domain.Exercise // joined words, of the names with and without their qualifier
	all    []domain.Exercise
	keys   [][]map[string]bool // per exercise: its name's variants
	saved  map[string]string   // name → exercise id, from earlier imports
}

func newMatcher(list []domain.Exercise, saved map[string]string) *matcher {
	m := &matcher{byID: map[string]domain.Exercise{}, byName: map[string]domain.Exercise{}, joined: map[string]domain.Exercise{}, all: list, saved: saved}
	for _, e := range list {
		m.byID[e.ID] = e
		names := []string{e.Name}
		if e.NameFr != "" {
			names = append(names, e.NameFr) // an export in French
		}
		var ks []map[string]bool
		for _, n := range names {
			if _, dup := m.byName[strings.ToLower(n)]; !dup || e.Custom {
				m.byName[strings.ToLower(n)] = e // one's own exercise wins over the library's
			}
			ks = append(ks, variants(n)...)
		}
		m.keys = append(m.keys, ks)
		for _, k := range ks {
			if _, dup := m.joined[joined(k)]; !dup {
				m.joined[joined(k)] = e
			}
		}
	}
	return m
}

// match is the exercise name stands for: the one picked last import, the one
// with that name or the same words, else the one whose words are most alike;
// false for none.
func (m *matcher) match(name string) (domain.Exercise, bool) {
	if e, ok := m.byID[m.saved[name]]; ok {
		return e, true
	}
	if e, ok := m.byName[strings.ToLower(strings.TrimSpace(name))]; ok {
		return e, true
	}
	keys := variants(name)
	for _, k := range keys {
		if e, ok := m.joined[joined(k)]; ok {
			return e, true
		}
	}
	best, bestScore := -1, 0.0
	for i, ks := range m.keys {
		score := 0.0
		for _, k := range keys {
			for _, c := range ks {
				score = max(score, jaccard(k, c))
			}
		}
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
