package sqlite

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

func TestMembers(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	admin, _ := s.CreateUser(ctx, domain.User{Email: "admin@b.c", Name: "Zed", PasswordHash: "h", IsAdmin: true})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", Name: "bo", PasswordHash: "h"})
	al, _ := s.CreateUser(ctx, domain.User{Email: "al@b.c", Name: "Al", PasswordHash: "h"})

	us, err := s.ListUsers(ctx)
	if err != nil || len(us) != 3 || us[0].ID != al.ID || us[1].ID != bo.ID || us[2].ID != admin.ID {
		t.Fatalf("by name, any case: %+v, %v", us, err)
	}
	if err := s.SetAdmin(ctx, bo.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, bo.ID); !got.IsAdmin {
		t.Error("bo isn't admin")
	}
	if err := s.SetAdmin(ctx, "nope", true); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}
}

// Deleting an account takes everything of it, in every table, and nothing of anyone else's.
func TestDeleteUser(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Name: "Ana", PasswordHash: "h", IsAdmin: true})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", Name: "Bo", PasswordHash: "h"})
	if _, err := s.SyncLibrary(ctx, "v1", []domain.Exercise{libraryRow("bench", "Bench Press")}); err != nil {
		t.Fatal(err)
	}
	lib, _ := s.ListExercises(ctx, ana.ID)
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	both := func(u domain.User) (domain.Workout, domain.Exercise) {
		sled, err := s.CreateExercise(ctx, domain.Exercise{OwnerID: u.ID, Name: "Sled", Kind: domain.KindWeightReps, Category: "strength",
			Equipment: "other", PrimaryMuscles: []string{"quadriceps"}})
		if err != nil {
			t.Fatal(err)
		}
		exs := []domain.WorkoutExercise{
			{ExerciseID: lib[0].ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(1), Reps: ptr(1)}}},
			{ExerciseID: sled.ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(1), Reps: ptr(1)}}},
		}
		r, err := s.CreateRoutine(ctx, domain.Routine{UserID: u.ID, Name: "R", Exercises: []domain.RoutineExercise{{ExerciseID: sled.ID}}})
		if err != nil {
			t.Fatal(err)
		}
		w, err := s.PutWorkout(ctx, domain.Workout{ID: ids.New(), UserID: u.ID, RoutineID: r.ID, Title: "W", StartedAt: at, EndedAt: at, Exercises: exs})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateMeasurement(ctx, domain.Measurement{UserID: u.ID, Kind: domain.MeasureWeight, Value: 80000, MeasuredAt: at}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SavePushSubscription(ctx, domain.PushSubscription{UserID: u.ID, Endpoint: "https://fcm.googleapis.com/" + u.ID, P256dh: "k", Auth: "a"}); err != nil {
			t.Fatal(err)
		}
		if err := s.SaveImportMappings(ctx, u.ID, map[string]string{"Sled Push": sled.ID}); err != nil {
			t.Fatal(err)
		}
		if err := s.CreateSession(ctx, domain.Session{TokenHash: "t-" + u.ID, UserID: u.ID, ExpiresAt: at.Add(24 * time.Hour * 365)}); err != nil {
			t.Fatal(err)
		}
		return w, sled
	}
	anaW, _ := both(ana)
	boW, boSled := both(bo)
	if err := s.CreateFriendship(ctx, social.Friendship{RequesterID: bo.ID, AddresseeID: ana.ID, CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	_ = s.AddKudos(ctx, anaW.ID, bo.ID, at)
	_ = s.AddKudos(ctx, boW.ID, ana.ID, at)
	if _, err := s.CreateComment(ctx, social.Comment{ItemID: anaW.ID, Author: social.Person{ID: bo.ID}, Body: "nice", CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateComment(ctx, social.Comment{ItemID: boW.ID, Author: social.Person{ID: ana.ID}, Body: "you too", CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateInvite(ctx, domain.Invite{TokenHash: "inv", Email: "cy@b.c", CreatedBy: bo.ID, ExpiresAt: at.Add(time.Hour * 24 * 365)}); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteUser(ctx, bo.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(ctx, bo.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
	if _, err := s.GetUser(ctx, bo.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Error("Bo is still there")
	}
	// Every row of Bo's, in every table that has a user, is gone.
	for _, q := range []string{
		"SELECT count(*) FROM sessions WHERE user_id = ?", "SELECT count(*) FROM invites WHERE created_by = ?",
		"SELECT count(*) FROM exercises WHERE owner_id = ?", "SELECT count(*) FROM routines WHERE user_id = ?",
		"SELECT count(*) FROM routine_folders WHERE user_id = ?", "SELECT count(*) FROM workouts WHERE user_id = ?",
		"SELECT count(*) FROM friendships WHERE user_a = ? OR user_b = ?", "SELECT count(*) FROM kudos WHERE user_id = ?",
		"SELECT count(*) FROM comments WHERE user_id = ?", "SELECT count(*) FROM measurements WHERE user_id = ?",
		"SELECT count(*) FROM import_mappings WHERE user_id = ?", "SELECT count(*) FROM push_subscriptions WHERE user_id = ?",
	} {
		var n int
		args := []any{bo.ID}
		if strings.Count(q, "?") == 2 {
			args = append(args, bo.ID)
		}
		if err := s.db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d left, %v", q, n, err)
		}
	}
	if _, err := s.GetExercise(ctx, boSled.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Error("Bo's exercise is still there")
	}
	// Ana keeps all of hers; Bo's kudos and comment on her workout go.
	if _, err := s.FindWorkout(ctx, anaW.ID); err != nil {
		t.Errorf("Ana's workout: %v", err)
	}
	if rs, _ := s.ListRoutines(ctx, ana.ID); len(rs) != 1 {
		t.Errorf("Ana's routines = %d", len(rs))
	}
	if cs, _ := s.ListComments(ctx, anaW.ID); len(cs) != 0 {
		t.Errorf("Bo's comment stayed: %+v", cs)
	}
	if _, err := s.GetSession(ctx, "t-"+ana.ID); err != nil {
		t.Errorf("Ana's session: %v", err)
	}
}
