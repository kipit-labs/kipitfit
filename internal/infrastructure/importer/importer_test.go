package importer

import (
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

var paris, _ = time.LoadLocation("Europe/Paris")

func TestHevy(t *testing.T) {
	csv := `"title","start_time","end_time","description","exercise_title","superset_id","exercise_notes","set_index","set_type","weight_kg","reps","distance_km","duration_seconds","rpe"
"Push","21 Nov 2026, 18:00","21 Nov 2026, 19:05","Good one","Bench Press (Barbell)","0","Elbows in","0","warmup","40","10","","",""
"Push","21 Nov 2026, 18:00","21 Nov 2026, 19:05","Good one","Bench Press (Barbell)","0","Elbows in","1","normal","102.5","5","","","8.5"
"Push","21 Nov 2026, 18:00","21 Nov 2026, 19:05","Good one","Plank","","","0","failure","","","","60","7.3"
"Run","20 Nov 2026, 07:00","20 Nov 2026, 07:30","","Running","","","0","normal","","","5.2","1800",""
`
	f, err := Parser{}.ParseWorkouts([]byte(csv), domain.UnitLb, paris)
	if err != nil {
		t.Fatal(err)
	}
	if f.Source != domain.SourceHevy || len(f.Workouts) != 2 {
		t.Fatalf("file = %+v", f)
	}
	run, push := f.Workouts[0], f.Workouts[1]
	if run.Title != "Run" || !run.StartedAt.Equal(time.Date(2026, 11, 20, 6, 0, 0, 0, time.UTC)) {
		t.Errorf("run = %+v", run)
	}
	if push.Notes != "Good one" || !push.EndedAt.Equal(time.Date(2026, 11, 21, 18, 5, 0, 0, time.UTC)) || len(push.Exercises) != 2 {
		t.Fatalf("push = %+v", push)
	}
	bench := push.Exercises[0]
	if bench.Name != "Bench Press (Barbell)" || bench.Superset != "A" || bench.Notes != "Elbows in" || len(bench.Sets) != 2 {
		t.Fatalf("bench = %+v", bench)
	}
	// weight_kg is kg whatever unit the caller says.
	if s := bench.Sets[1]; s.Type != domain.SetNormal || *s.WeightG != 102500 || *s.Reps != 5 || *s.RPE != 85 {
		t.Errorf("bench set = %+v", s)
	}
	if s := bench.Sets[0]; s.Type != domain.SetWarmup || s.RPE != nil {
		t.Errorf("warm-up = %+v", s)
	}
	// An RPE the app can't hold (7.3) is left out.
	if s := push.Exercises[1].Sets[0]; s.Type != domain.SetFailure || *s.DurationS != 60 || s.RPE != nil || s.WeightG != nil {
		t.Errorf("plank = %+v", s)
	}
	if s := run.Exercises[0].Sets[0]; *s.DistanceM != 5200 || *s.DurationS != 1800 {
		t.Errorf("run set = %+v", s)
	}
}

func TestHevyPounds(t *testing.T) {
	csv := "title,start_time,end_time,description,exercise_title,superset_id,exercise_notes,set_index,set_type,weight_lbs,reps,distance_miles,duration_seconds,rpe\n" +
		"Legs,\"21 Nov 2026, 18:00\",\"21 Nov 2026, 19:00\",,Squat (Barbell),,,0,dropset,225,5,,,\n"
	f, err := Parser{}.ParseWorkouts([]byte(csv), domain.UnitKg, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if s := f.Workouts[0].Exercises[0].Sets[0]; *s.WeightG != 102058 || s.Type != domain.SetDrop {
		t.Errorf("set = %+v", s)
	}
}

func TestStrong(t *testing.T) {
	csv := "Workout #;Date;Workout Name;Duration (sec);Exercise Name;Set Order;Weight (kg);Reps;RPE;Distance (meters);Seconds;Notes;Workout Notes\n" +
		"1;2026-11-21 18:00:00;Push;3900;Bench Press (Barbell);W;40;10;;;;;\n" +
		"1;2026-11-21 18:00:00;Push;3900;Bench Press (Barbell);1;102,5;5;8;;;Solid;\n" +
		"1;2026-11-21 18:00:00;Push;3900;Bench Press (Barbell);Rest Timer;;;;;90;;\n"
	f, err := Parser{}.ParseWorkouts([]byte(csv), domain.UnitLb, paris)
	if err != nil {
		t.Fatal(err)
	}
	w := f.Workouts[0]
	if f.Source != domain.SourceStrong || w.Title != "Push" || len(w.Exercises[0].Sets) != 2 {
		t.Fatalf("file = %+v", f)
	}
	if w.EndedAt.Sub(w.StartedAt) != 3900*time.Second || w.Exercises[0].Notes != "Solid" {
		t.Errorf("workout = %+v", w)
	}
	// "Weight (kg)" says its unit; a decimal comma reads.
	if s := w.Exercises[0].Sets[1]; *s.WeightG != 102500 || *s.RPE != 80 || s.Type != domain.SetNormal {
		t.Errorf("set = %+v", s)
	}
}

func TestStrongClassic(t *testing.T) {
	csv := "Date,Workout Name,Duration,Exercise Name,Set Order,Weight,Reps,Distance,Seconds,Notes,Workout Notes,RPE\n" +
		"2026-11-21 18:00:00,Legs,1h 5m,Squat (Barbell),1,225,5,0,0,,,\n" +
		"2026-11-21 18:00:00,Legs,1h 5m,Leg Press,1,300,10,0,0,,,\n"
	f, err := Parser{}.ParseWorkouts([]byte(csv), domain.UnitLb, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	w := f.Workouts[0]
	if w.EndedAt.Sub(w.StartedAt) != 65*time.Minute || len(w.Exercises) != 2 {
		t.Fatalf("workout = %+v", w)
	}
	// No unit stated: the caller's (lb); zero distance and seconds are left out.
	if s := w.Exercises[0].Sets[0]; *s.WeightG != 102058 || s.DistanceM != nil || s.DurationS != nil {
		t.Errorf("set = %+v", s)
	}
}

func TestNotAnExport(t *testing.T) {
	for _, csv := range []string{"", "a,b,c\n1,2,3\n", "\x00\x01binary"} {
		if _, err := (Parser{}).ParseWorkouts([]byte(csv), domain.UnitKg, time.UTC); !domain.IsKind(err, domain.ErrImportFormat) {
			t.Errorf("%q: %v", csv, err)
		}
	}
	bad := "Date,Workout Name,Duration,Exercise Name,Set Order,Weight,Reps\nyesterday,Legs,1h,Squat,1,100,5\n"
	if _, err := (Parser{}).ParseWorkouts([]byte(bad), domain.UnitKg, time.UTC); !domain.IsKind(err, domain.ErrImportFormat) {
		t.Errorf("bad date: %v", err)
	}
}

func ptr[T any](v T) *T { return &v }

// Strong labels newer columns: pounds and metres read as such whatever the unit.
func TestStrongLabelled(t *testing.T) {
	csv := "Date,Workout Name,Duration,Exercise Name,Set Order,Weight (lbs),Reps,Distance (meters),Seconds\n" +
		"2026-11-21 18:00:00,Legs,45m,Squat (Barbell),1,225,5,,\n" +
		"2026-11-21 18:00:00,Legs,45m,Sled,1,,,40,30\n"
	f, err := Parser{}.ParseWorkouts([]byte(csv), domain.UnitKg, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	w := f.Workouts[0]
	if w.EndedAt.Sub(w.StartedAt) != 45*time.Minute || *w.Exercises[0].Sets[0].WeightG != 102058 || *w.Exercises[1].Sets[0].DistanceM != 40 {
		t.Errorf("workout = %+v", w)
	}
}

// A value that isn't a number fails the file, naming its line.
func TestBadNumber(t *testing.T) {
	csv := "Date,Workout Name,Duration,Exercise Name,Set Order,Weight,Reps\n" +
		"2026-11-21 18:00:00,Legs,1h,Squat,1,100,5\n" +
		"2026-11-21 18:00:00,Legs,1h,Squat,2,heavy,5\n"
	_, err := Parser{}.ParseWorkouts([]byte(csv), domain.UnitKg, time.UTC)
	if !domain.IsKind(err, domain.ErrImportFormat) || !strings.Contains(err.Error(), "line 3") {
		t.Errorf("err = %v", err)
	}
}
