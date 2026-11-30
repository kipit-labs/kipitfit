package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

// People is the store as kipitid's client.People: the people of its world, by their subject at issuer. Those who
// haven't signed in here are users with no email.
type People struct {
	s      *Store
	issuer string
}

var _ client.People = People{}

// People keeps kipitid's people, issuer's subjects.
func (s *Store) People(issuer string) People { return People{s: s, issuer: issuer} }

// cursorSetting holds the sync's client.Cursor, as JSON.
const cursorSetting = "kipitid_cursor"

// UpsertUser keeps kipitid's profile and ban, not u.SessionsRevokedAt: that is any sign-out, of one kipitid session too,
// and the sign-ins from the user's other ones must still start sessions. RevokeSessions keeps the sign-outs everywhere.
func (p People) UpsertUser(ctx context.Context, u client.User) error {
	row := userRow{ID: ids.New(), Name: u.Name, Issuer: p.issuer, Subject: u.Subject, Language: u.Language, Unit: domain.Unit(u.Unit),
		Visibility: u.Visibility, CreatedAt: now(), Banned: u.Banned}
	// Values kipitfit doesn't know (kipitid's newer ones) take a default rather than stall the sync every link waits on.
	if row.Language != "en" && row.Language != "fr" {
		row.Language = ""
	}
	if row.Unit != domain.UnitLb {
		row.Unit = domain.UnitKg
	}
	if row.Visibility == "" {
		row.Visibility = social.VisibilityFriends
	} else if !row.Visibility.Valid() {
		row.Visibility = social.VisibilityPrivate // the strictest
	}
	return p.s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// A link kipitid hasn't settled yet, made before kipitfit knew kipitid, gets kipitid's profile here first.
		var owed string
		err := tx.NewSelect().Model((*userRow)(nil)).Column("id").Where("issuer = ? AND subject = ? AND kipitid_owed = 1", p.issuer, u.Subject).
			Scan(ctx, &owed)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return mapErr(err)
		}
		if owed != "" {
			if err := keepVisibility(ctx, tx, owed, row.Visibility); err != nil {
				return err
			}
		}
		_, err = tx.NewInsert().Model(&row).On("CONFLICT (issuer, subject) DO UPDATE").
			Set("name = EXCLUDED.name").Set("language = EXCLUDED.language").Set("unit = EXCLUDED.unit").
			Set("visibility = EXCLUDED.visibility").Set("banned = EXCLUDED.banned").Exec(ctx)
		return mapErr(err)
	})
}

// DeleteUser deletes the user as their own account deletion does: every table with a user column cascades. kipitfit
// keeps no media of users (the bucket holds packs only).
func (p People) DeleteUser(ctx context.Context, subject string) error {
	_, err := p.s.db.NewDelete().Model((*userRow)(nil)).Where("issuer = ? AND subject = ?", p.issuer, subject).Exec(ctx)
	return mapErr(err)
}

// RevokeSessions ends the user's sessions from before: with a sid, those signed in from that kipitid session and those
// that recorded none (from before kipitfit kept it). From before is made here before it, or signed in at kipitid
// before it (auth_at, kipitid's clock like before): a sign-in held past the sign-out starts a session dated after it.
// A sign-out everywhere (no sid) also keeps before for the sign-ins kipitid made earlier, still to start one.
func (p People) RevokeSessions(ctx context.Context, subject, sid string, before time.Time) error {
	return p.s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if sid == "" {
			if _, err := tx.NewUpdate().Model((*userRow)(nil)).Set("sessions_revoked_at = ?", stamp(before)).
				Where("issuer = ? AND subject = ?", p.issuer, subject).
				Where("sessions_revoked_at IS NULL OR sessions_revoked_at < ?", stamp(before)).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		q := tx.NewDelete().Model((*sessionRow)(nil)).
			Where("user_id IN (SELECT id FROM users WHERE issuer = ? AND subject = ?)", p.issuer, subject).
			Where("created_at < ? OR auth_at < ?", stamp(before), stamp(before))
		if sid != "" {
			q = q.Where("sid = ? OR sid = ''", sid)
		}
		_, err := q.Exec(ctx)
		return mapErr(err)
	})
}

func (p People) UserID(ctx context.Context, subject string) (string, error) {
	var id string
	err := p.s.db.NewSelect().Model((*userRow)(nil)).Column("id").Where("issuer = ? AND subject = ?", p.issuer, subject).Scan(ctx, &id)
	return id, mapErr(err)
}

func (p People) Subject(ctx context.Context, userID string) (string, error) {
	var subject string
	err := p.s.db.NewSelect().Model((*userRow)(nil)).Column("subject").Where("id = ? AND issuer = ?", userID, p.issuer).Scan(ctx, &subject)
	return subject, mapErr(err)
}

func (p People) Subjects(ctx context.Context) ([]string, error) {
	var subjects []string
	err := p.s.db.NewSelect().Model((*userRow)(nil)).Column("subject").Where("issuer = ?", p.issuer).Order("subject").Scan(ctx, &subjects)
	return subjects, mapErr(err)
}

func (p People) Cursor(ctx context.Context) (client.Cursor, error) {
	var c client.Cursor
	raw, err := p.s.Setting(ctx, cursorSetting)
	if err != nil || raw == "" {
		return c, err
	}
	return c, json.Unmarshal([]byte(raw), &c)
}

func (p People) SetCursor(ctx context.Context, c client.Cursor) error {
	b, _ := json.Marshal(c)
	return p.s.SetSetting(ctx, cursorSetting, string(b))
}
