package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

type pushRow struct {
	bun.BaseModel `bun:"table:push_subscriptions"`

	ID        string `bun:"id,pk"`
	UserID    string
	Name      string
	Endpoint  string
	P256dh    string `bun:"p256dh"`
	Auth      string
	CreatedAt time.Time
}

func (r pushRow) domain() domain.PushSubscription {
	return domain.PushSubscription{ID: r.ID, UserID: r.UserID, Name: r.Name, Endpoint: r.Endpoint, P256dh: r.P256dh, Auth: r.Auth, CreatedAt: r.CreatedAt}
}

func (s *Store) ListPushSubscriptions(ctx context.Context, userID string) ([]domain.PushSubscription, error) {
	var rows []pushRow
	if err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Order("created_at", "id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.PushSubscription, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) SavePushSubscription(ctx context.Context, p domain.PushSubscription) (domain.PushSubscription, error) {
	r := pushRow{ID: ids.New(), UserID: p.UserID, Name: p.Name, Endpoint: p.Endpoint, P256dh: p.P256dh, Auth: p.Auth, CreatedAt: time.Now().UTC()}
	_, err := s.db.NewInsert().Model(&r).
		On("CONFLICT (endpoint) DO UPDATE").
		Set("user_id = EXCLUDED.user_id, name = EXCLUDED.name, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth, created_at = EXCLUDED.created_at").
		Exec(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) DeletePushSubscription(ctx context.Context, userID, endpoint string) error {
	_, err := s.db.NewDelete().Model((*pushRow)(nil)).Where("user_id = ? AND endpoint = ?", userID, endpoint).Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeletePushEndpoint(ctx context.Context, endpoint string) error {
	_, err := s.db.NewDelete().Model((*pushRow)(nil)).Where("endpoint = ?", endpoint).Exec(ctx)
	return mapErr(err)
}

type settingRow struct {
	bun.BaseModel `bun:"table:settings"`

	Key   string `bun:"key,pk"`
	Value string
}

func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	var r settingRow
	err := s.db.NewSelect().Model(&r).Where("key = ?", key).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return r.Value, mapErr(err)
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	return setSetting(ctx, s.db, key, value)
}

func setSetting(ctx context.Context, db bun.IDB, key, value string) error {
	_, err := db.NewInsert().Model(&settingRow{Key: key, Value: value}).On("CONFLICT (key) DO UPDATE").Set("value = EXCLUDED.value").Exec(ctx)
	return mapErr(err)
}
