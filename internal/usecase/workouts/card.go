package workouts

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// cardExercises is how many exercises a card lists before "+n more".
const cardExercises = 3

// cardWords are a card's words, by language.
var cardWords = map[string]struct {
	duration, volume, sets, records string
	set, setsN, more, moreN         string
	weekdays, months                []string
	date                            func(t time.Time, weekdays, months []string) string
}{
	"en": {"Duration", "Volume", "Sets", "Records", "%d set", "%d sets", "+%d more exercise", "+%d more exercises",
		[]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
		[]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
		func(t time.Time, wd, m []string) string {
			return fmt.Sprintf("%s, %s %d, %d", wd[t.Weekday()], m[t.Month()-1], t.Day(), t.Year())
		}},
	"fr": {"Durée", "Volume", "Séries", "Records", "%d série", "%d séries", "+%d autre exercice", "+%d autres exercices",
		[]string{"dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."},
		[]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
		func(t time.Time, wd, m []string) string {
			return fmt.Sprintf("%s %d %s %d", wd[t.Weekday()], t.Day(), m[t.Month()-1], t.Year())
		}},
}

// Card is the link preview of a public workout, in its owner's language and
// unit; any other workout is not found, nor is one whose owner has a block with me ("" signed out).
func (s *Service) Card(ctx context.Context, me domain.User, id string) (domain.WorkoutCard, error) {
	w, err := s.GetWorkout(ctx, domain.User{}, id)
	if err != nil {
		return domain.WorkoutCard{}, err
	}
	if blocked, err := s.social.Blocked(ctx, me.ID, w.UserID); err != nil {
		return domain.WorkoutCard{}, err
	} else if blocked {
		return domain.WorkoutCard{}, domain.ErrNotFound
	}
	owner, err := s.users.GetUser(ctx, w.UserID)
	if err != nil {
		return domain.WorkoutCard{}, err
	}
	words, ok := cardWords[owner.Language]
	if !ok {
		words = cardWords["en"]
	}
	plural := func(one, many string, n int) string {
		if n == 1 {
			return fmt.Sprintf(one, n)
		}
		return fmt.Sprintf(many, n)
	}
	sets := 0
	var exercises []string
	for i, e := range w.Exercises {
		sets += len(e.Sets)
		if i < cardExercises && e.Exercise != nil {
			name := e.Exercise.Name
			if owner.Language == "fr" && e.Exercise.NameFr != "" {
				name = e.Exercise.NameFr
			}
			exercises = append(exercises, name+", "+plural(words.set, words.setsN, len(e.Sets)))
		}
	}
	if more := len(w.Exercises) - cardExercises; more > 0 {
		exercises = append(exercises, plural(words.more, words.moreN, more))
	}
	facts := []domain.Fact{
		{Label: words.duration, Value: duration(int(w.EndedAt.Sub(w.StartedAt).Seconds()))},
		{Label: words.volume, Value: weight(w.VolumeG, owner.Unit, owner.Language)},
		{Label: words.sets, Value: strconv.Itoa(sets)},
	}
	if len(w.Records) > 0 {
		facts = append(facts, domain.Fact{Label: words.records, Value: strconv.Itoa(len(w.Records))})
	}
	name := owner.Name
	if name == "" {
		name = "kipitfit"
	}
	// shortcut: the date is UTC, as the server doesn't know the owner's time zone; store one on the account if a late
	// workout shows the wrong day.
	byline := name + ", " + words.date(w.StartedAt.UTC(), words.weekdays, words.months)
	summary := byline + " (" + strings.Join([]string{facts[0].Value, facts[1].Value, plural(words.set, words.setsN, sets)}, ", ") + ")"
	return domain.WorkoutCard{Title: w.Title, Byline: byline, Summary: summary, Facts: facts, Exercises: exercises}, nil
}

// CardPNG draws the card of a public workout.
func (s *Service) CardPNG(ctx context.Context, me domain.User, id string) ([]byte, error) {
	c, err := s.Card(ctx, me, id)
	if err != nil {
		return nil, err
	}
	return s.cards.RenderCard(c)
}

// duration is m:ss, or h:mm:ss from an hour, as the app shows it.
func duration(s int) string {
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// weight is grams in unit as the app shows them: kg to 0.01, lb to 0.5,
// grouped by thousands ("1,000.5" in English, "1 000,5" in French).
func weight(g int, unit domain.Unit, lang string) string {
	v := math.Round(float64(g)/10) / 100
	if unit != domain.UnitLb {
		unit = domain.UnitKg
	} else {
		v = math.Round(float64(g)/453.59237*2) / 2
	}
	whole, frac, _ := strings.Cut(strconv.FormatFloat(v, 'f', -1, 64), ".")
	group, point := ",", "."
	if lang == "fr" {
		group, point = " ", ","
	}
	var b strings.Builder
	for i, d := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteString(group)
		}
		b.WriteRune(d)
	}
	if frac != "" {
		b.WriteString(point + frac)
	}
	return b.String() + " " + string(unit)
}
