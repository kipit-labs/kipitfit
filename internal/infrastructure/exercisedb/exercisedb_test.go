package exercisedb

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func TestKind(t *testing.T) {
	for _, c := range []struct {
		name, category, equipment, force string
		want                             domain.Kind
	}{
		{"Barbell Bench Press - Medium Grip", "strength", "barbell", "push", domain.KindWeightReps},
		{"Pullups", "strength", "body_only", "pull", domain.KindRepsOnly},
		{"Plank", "strength", "body_only", "static", domain.KindDuration},
		{"Hamstring Stretch", "stretching", "none", "static", domain.KindDuration},
		{"Running, Treadmill", "cardio", "machine", "", domain.KindDistanceDuration},
		{"Band Assisted Pull-Up", "strength", "other", "pull", domain.KindAssistedBodyweight},
		{"Weighted Pull Ups", "strength", "other", "pull", domain.KindWeightedBodyweight},
		{"Weighted Jump Squat", "strength", "barbell", "push", domain.KindWeightReps},
		{"Weighted Crunches", "strength", "medicine_ball", "pull", domain.KindWeightReps},
	} {
		e := domain.Exercise{Name: c.name, Category: c.category, Equipment: c.equipment, Force: c.force}
		if got := Kind(e); got != c.want {
			t.Errorf("Kind(%q) = %s, want %s", c.name, got, c.want)
		}
	}
}

func TestLoad(t *testing.T) {
	exs, err := Dataset{}.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(exs) != 876 {
		t.Fatalf("got %d exercises, want 876", len(exs))
	}
	slugs := map[string]bool{}
	for _, e := range exs {
		if e.Slug == "" || slugs[e.Slug] || e.Name == "" || len(e.PrimaryMuscles) == 0 || e.Kind == "" {
			t.Fatalf("bad exercise %+v", e)
		}
		slugs[e.Slug] = true
	}
	if !slugs["Barbell_Bench_Press_-_Medium_Grip"] {
		t.Error("bench press missing")
	}
	for _, e := range exs {
		if e.Slug == "Barbell_Bench_Press_-_Medium_Grip" && e.NameFr != "Développé couché à la barre" {
			t.Errorf("bench press in French = %q", e.NameFr)
		}
	}
	if (Dataset{}).Version() == "" {
		t.Error("no version")
	}
}

// Every exercise has its own French name, and the file names no other.
func TestNamesFr(t *testing.T) {
	exs, err := Dataset{}.Load()
	if err != nil {
		t.Fatal(err)
	}
	var fr map[string]string
	if err := json.Unmarshal(namesFr, &fr); err != nil {
		t.Fatal(err)
	}
	if len(fr) != len(exs) {
		t.Errorf("%d French names for %d exercises", len(fr), len(exs))
	}
	seen := map[string]string{}
	for _, e := range exs {
		if strings.TrimSpace(e.NameFr) != e.NameFr || e.NameFr == "" {
			t.Errorf("%s: French name %q", e.Slug, e.NameFr)
			continue
		}
		if other, dup := seen[strings.ToLower(e.NameFr)]; dup {
			t.Errorf("%s and %s are both %q", other, e.Slug, e.NameFr)
		}
		seen[strings.ToLower(e.NameFr)] = e.Slug
	}
}
