package workouts

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

// A public workout's card is worded in its owner's language and unit; any
// other workout has none.
func TestCard(t *testing.T) {
	ctx := context.Background()
	c := newEnv()
	lift, plank := c.byKind[domain.KindWeightReps], c.byKind[domain.KindDuration]
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	exs := []domain.WorkoutExercise{
		{ExerciseID: lift.ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(100000), Reps: ptr(5)}, {Type: domain.SetNormal, WeightG: ptr(102500), Reps: ptr(4)}}},
		{ExerciseID: plank.ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, DurationS: ptr(60)}}},
		{ExerciseID: lift.ID, Sets: []domain.WorkoutSet{{Type: domain.SetWarmup, WeightG: ptr(20000), Reps: ptr(10)}}},
		{ExerciseID: plank.ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, DurationS: ptr(30)}}},
	}
	public, private := ids.New(), ids.New()
	for id, v := range map[string]social.Visibility{public: social.VisibilityPublic, private: ""} {
		if _, err := c.PutWorkout(ctx, c.me, id, domain.Workout{Title: "Push", Visibility: v, StartedAt: at, EndedAt: at.Add(65 * time.Minute), Exercises: exs}); err != nil {
			t.Fatal(err)
		}
	}

	card, err := c.Card(ctx, domain.User{}, public)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.WorkoutCard{Title: "Push", Byline: "Me · Fri, Nov 20, 2026", Summary: "Me · Fri, Nov 20, 2026 · 1:05:00 · 910 kg · 5 sets",
		Facts:     []domain.Fact{{Label: "Duration", Value: "1:05:00"}, {Label: "Volume", Value: "910 kg"}, {Label: "Sets", Value: "5"}},
		Exercises: []string{"weight_reps · 2 sets", "duration · 1 set", "weight_reps · 1 set", "+1 more exercise"}}
	if card.Title != want.Title || card.Byline != want.Byline || card.Summary != want.Summary || !slices.Equal(card.Facts, want.Facts) || !slices.Equal(card.Exercises, want.Exercises) {
		t.Errorf("card = %+v\nwant   %+v", card, want)
	}

	// In French and pounds.
	c.users.byID[c.me.ID] = domain.User{Account: accounts.Account{ID: c.me.ID, Name: "Me", Language: "fr"}, Unit: domain.UnitLb, Visibility: social.VisibilityFriends}
	card, _ = c.Card(ctx, domain.User{}, public)
	if card.Byline != "Me · ven. 20 nov. 2026" || !slices.Equal(card.Facts, []domain.Fact{{Label: "Durée", Value: "1:05:00"}, {Label: "Volume", Value: "2 006 lb"}, {Label: "Séries", Value: "5"}}) ||
		card.Summary != "Me · ven. 20 nov. 2026 · 1:05:00 · 2 006 lb · 5 séries" || card.Exercises[0] != "poids_reps · 2 séries" || card.Exercises[1] != "duration · 1 série" || card.Exercises[3] != "+1 autre exercice" {
		t.Errorf("French card = %+v", card)
	}

	if _, err := c.Card(ctx, domain.User{}, private); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("friends-only card: %v", err)
	}
	png, err := c.CardPNG(ctx, domain.User{}, public)
	if err != nil || string(png) != "png:Push" {
		t.Errorf("png = %q, %v", png, err)
	}
}
