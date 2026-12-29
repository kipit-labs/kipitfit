package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

type programRow struct {
	bun.BaseModel `bun:"table:programs,alias:p"`

	ID        string `bun:"id,pk"`
	UserID    string
	Name      string
	Weeks     int
	StartedAt *time.Time
	CreatedAt time.Time
	Days      []programDayRow     `bun:"rel:has-many,join:id=program_id"`
	Sessions  []programSessionRow `bun:"rel:has-many,join:id=program_id"`
}

type programDayRow struct {
	bun.BaseModel `bun:"table:program_days,alias:pd"`

	ProgramID string `bun:"program_id,pk"`
	Position  int    `bun:"position,pk"`
	RoutineID string
}

type programSessionRow struct {
	bun.BaseModel `bun:"table:program_sessions,alias:ps"`

	ProgramID string `bun:"program_id,pk"`
	Week      int    `bun:"week,pk"`
	Day       int    `bun:"day,pk"`
	WorkoutID string
	Workout   *workoutRow `bun:"rel:belongs-to,join:workout_id=id"`
}

// domain expects the sessions in order, the last one last.
func (r programRow) domain() domain.Program {
	p := domain.Program{ID: r.ID, UserID: r.UserID, Name: r.Name, Weeks: r.Weeks, StartedAt: r.StartedAt, CreatedAt: r.CreatedAt,
		Days: make([]domain.ProgramDay, len(r.Days))}
	for i, d := range r.Days {
		p.Days[i] = domain.ProgramDay{Day: d.Position, RoutineID: d.RoutineID}
	}
	if n := len(r.Sessions); n > 0 {
		s := r.Sessions[n-1]
		p.Last = &domain.ProgramSession{Week: s.Week, Day: s.Day, DoneAt: s.Workout.EndedAt}
	}
	return p
}

// programs selects into model with each program's days and what is done of it, in order.
func programs(db bun.IDB, model any) *bun.SelectQuery {
	return db.NewSelect().Model(model).
		Relation("Days", func(q *bun.SelectQuery) *bun.SelectQuery { return q.Order("pd.position") }).
		Relation("Sessions", func(q *bun.SelectQuery) *bun.SelectQuery { return q.Order("ps.week", "ps.day") }).
		Relation("Sessions.Workout", func(q *bun.SelectQuery) *bun.SelectQuery { return q.Column("ended_at") })
}

func (s *Store) ListPrograms(ctx context.Context, userID string) ([]domain.Program, error) {
	var rows []programRow
	err := programs(s.db, &rows).Where("p.user_id = ?", userID).Order("p.id").Scan(ctx)
	ps := make([]domain.Program, len(rows))
	for i, r := range rows {
		ps[i] = r.domain()
	}
	return ps, mapErr(err)
}

func (s *Store) CreateProgram(ctx context.Context, p domain.Program) (domain.Program, error) {
	p.ID, p.CreatedAt, p.StartedAt = ids.New(), now(), nil
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		row := programRow{ID: p.ID, UserID: p.UserID, Name: p.Name, Weeks: p.Weeks, CreatedAt: p.CreatedAt}
		if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
			return mapErr(err)
		}
		var err error
		p, err = putDays(ctx, tx, p)
		return err
	})
	return p, err
}

func (s *Store) UpdateProgram(ctx context.Context, p domain.Program) (domain.Program, error) {
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewUpdate().Model((*programRow)(nil)).Set("name = ?, weeks = ?", p.Name, p.Weeks).
			Where("id = ? AND user_id = ?", p.ID, p.UserID).Exec(ctx)); err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*programDayRow)(nil)).Where("program_id = ?", p.ID).Exec(ctx); err != nil {
			return mapErr(err)
		}
		var err error
		p, err = putDays(ctx, tx, p)
		return err
	})
	return p, err
}

// putDays writes p's days, at least one, and reads p back.
func putDays(ctx context.Context, tx bun.Tx, p domain.Program) (domain.Program, error) {
	days := make([]programDayRow, len(p.Days))
	for i, d := range p.Days {
		days[i] = programDayRow{ProgramID: p.ID, Position: i, RoutineID: d.RoutineID}
	}
	if _, err := tx.NewInsert().Model(&days).Exec(ctx); err != nil {
		return domain.Program{}, mapErr(err)
	}
	var row programRow
	err := programs(tx, &row).Where("p.id = ?", p.ID).Scan(ctx)
	return row.domain(), mapErr(err)
}

func (s *Store) DeleteProgram(ctx context.Context, userID, id string) error {
	return affected(s.db.NewDelete().Model((*programRow)(nil)).Where("id = ? AND user_id = ?", id, userID).Exec(ctx))
}

func (s *Store) StartProgram(ctx context.Context, userID, id string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewUpdate().Model((*programRow)(nil)).Set("started_at = NULL").
			Where("user_id = ? AND started_at IS NOT NULL", userID).Exec(ctx); err != nil {
			return mapErr(err)
		}
		if err := affected(tx.NewUpdate().Model((*programRow)(nil)).Set("started_at = ?", now()).
			Where("id = ? AND user_id = ?", id, userID).Exec(ctx)); err != nil {
			return err
		}
		_, err := tx.NewDelete().Model((*programSessionRow)(nil)).Where("program_id = ?", id).Exec(ctx)
		return mapErr(err)
	})
}

func (s *Store) StopProgram(ctx context.Context, userID, id string) error {
	return affected(s.db.NewUpdate().Model((*programRow)(nil)).Set("started_at = NULL").Where("id = ? AND user_id = ?", id, userID).Exec(ctx))
}

// putSession writes down w as the day of the program it says it is. A program gone meanwhile, a day already done or a
// workout already written down (a finish sent again) change nothing: the workout is what matters.
func putSession(ctx context.Context, tx bun.Tx, w domain.Workout) error {
	if w.Program == nil {
		return nil
	}
	_, err := tx.NewRaw(`INSERT INTO program_sessions (program_id, week, day, workout_id)
		SELECT p.id, ?, ?, ? FROM programs AS p WHERE p.id = ? AND p.user_id = ? ON CONFLICT DO NOTHING`,
		w.Program.Week, w.Program.Day, w.ID, w.Program.ID, w.UserID).Exec(ctx)
	return mapErr(err)
}
