package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

type passkeyRow struct {
	bun.BaseModel `bun:"table:passkeys"`

	ID           string `bun:"id,pk"`
	UserID       string
	Name         string
	CredentialID string
	Credential   string
	CreatedAt    time.Time
	LastUsedAt   bun.NullTime
}

func (r passkeyRow) domain() domain.Passkey {
	return domain.Passkey{ID: r.ID, UserID: r.UserID, Name: r.Name, CredentialID: r.CredentialID, Credential: r.Credential,
		CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt.Time}
}

func (s *Store) ListPasskeys(ctx context.Context, userID string) ([]domain.Passkey, error) {
	var rows []passkeyRow
	if err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Order("created_at", "id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Passkey, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) CreatePasskey(ctx context.Context, p domain.Passkey) (domain.Passkey, error) {
	r := passkeyRow{ID: ids.New(), UserID: p.UserID, Name: p.Name, CredentialID: p.CredentialID, Credential: p.Credential, CreatedAt: now()}
	if _, err := s.db.NewInsert().Model(&r).Exec(ctx); err != nil {
		return domain.Passkey{}, mapErr(err)
	}
	return r.domain(), nil
}

func (s *Store) GetPasskeyByCredentialID(ctx context.Context, credentialID string) (domain.Passkey, error) {
	var r passkeyRow
	err := s.db.NewSelect().Model(&r).Where("credential_id = ?", credentialID).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) PasskeyUsed(ctx context.Context, id, credential string, at time.Time) error {
	_, err := s.db.NewUpdate().Model((*passkeyRow)(nil)).Set("credential = ?", credential).
		Set("last_used_at = ?", at.UTC().Truncate(time.Microsecond)).Where("id = ?", id).Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeletePasskey(ctx context.Context, userID, id string) error {
	res, err := s.db.NewDelete().Model((*passkeyRow)(nil)).Where("user_id = ?", userID).Where("id = ?", id).Exec(ctx)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
