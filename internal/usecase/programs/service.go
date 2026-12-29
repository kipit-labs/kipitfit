// Package programs runs multi-week plans made of the user's routines.
package programs

import (
	"context"
	"fmt"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/routines"
)

var (
	ErrWeeks = domain.Coded(domain.ErrInvalid, "program_weeks_invalid", fmt.Sprintf("a program lasts 1 to %d weeks", domain.MaxProgramWeeks))
	ErrDays  = domain.Coded(domain.ErrInvalid, "program_days_invalid", fmt.Sprintf("a program has 1 to %d workouts a week", domain.MaxProgramDays))
)

func init() {
	ErrWeeks.Params = map[string]any{"max": domain.MaxProgramWeeks}
	ErrDays.Params = map[string]any{"max": domain.MaxProgramDays}
}

// Service keeps each user's programs and which one they follow. What is done of it comes with the workouts.
type Service struct {
	repo     domain.ProgramRepository
	routines *routines.Service
}

func NewService(repo domain.ProgramRepository, rt *routines.Service) *Service {
	return &Service{repo: repo, routines: rt}
}

// Input is a program to create, or what replaces one: Routines are a week's, in order.
type Input struct {
	Name     string   `json:"name"`
	Weeks    int      `json:"weeks"`
	Routines []string `json:"routines"`
}

func (s *Service) List(ctx context.Context, me domain.User) ([]domain.Program, error) {
	return s.repo.ListPrograms(ctx, me.ID)
}

func (s *Service) Create(ctx context.Context, me domain.User, in Input) (domain.Program, error) {
	p, err := s.check(ctx, me, in)
	if err != nil {
		return domain.Program{}, err
	}
	return s.repo.CreateProgram(ctx, p)
}

func (s *Service) Update(ctx context.Context, me domain.User, id string, in Input) (domain.Program, error) {
	p, err := s.check(ctx, me, in)
	if err != nil {
		return domain.Program{}, err
	}
	p.ID = id
	return s.repo.UpdateProgram(ctx, p)
}

func (s *Service) Delete(ctx context.Context, me domain.User, id string) error {
	return s.repo.DeleteProgram(ctx, me.ID, id)
}

// Start makes me follow program id from its first day, instead of any other.
func (s *Service) Start(ctx context.Context, me domain.User, id string) error {
	return s.repo.StartProgram(ctx, me.ID, id)
}

func (s *Service) Stop(ctx context.Context, me domain.User, id string) error {
	return s.repo.StopProgram(ctx, me.ID, id)
}

// check validates in as a program of me's, its routines too.
func (s *Service) check(ctx context.Context, me domain.User, in Input) (domain.Program, error) {
	p := domain.Program{UserID: me.ID, Weeks: in.Weeks}
	var err error
	if p.Name, err = domain.Title(in.Name); err != nil {
		return domain.Program{}, err
	}
	if in.Weeks < 1 || in.Weeks > domain.MaxProgramWeeks {
		return domain.Program{}, ErrWeeks
	}
	if len(in.Routines) == 0 || len(in.Routines) > domain.MaxProgramDays {
		return domain.Program{}, ErrDays
	}
	for i, id := range in.Routines {
		if _, err := s.routines.GetRoutine(ctx, me, id); err != nil {
			return domain.Program{}, err
		}
		p.Days = append(p.Days, domain.ProgramDay{Day: i, RoutineID: id})
	}
	return p, nil
}
