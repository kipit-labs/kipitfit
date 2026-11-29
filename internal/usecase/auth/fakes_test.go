package auth

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// fakeUsers keeps accounts, sessions and invites in memory, like the SQLite
// store: emails are unique, expired sessions and used or expired invites are
// not found.
type fakeUsers struct {
	users    map[string]domain.User
	sessions map[string]domain.Session
	touches  int // TouchSession calls
	resets   map[string]domain.PasswordReset
	invites  map[string]domain.Invite
	n        int
}

func newFakeUsers() *fakeUsers {
	return &fakeUsers{users: map[string]domain.User{}, sessions: map[string]domain.Session{}, resets: map[string]domain.PasswordReset{}, invites: map[string]domain.Invite{}}
}

func (f *fakeUsers) id() string {
	f.n++
	return fmt.Sprint(f.n)
}

func (f *fakeUsers) CountUsers(context.Context) (int, error) {
	n := 0
	for _, u := range f.users {
		if u.Joined() {
			n++
		}
	}
	return n, nil
}

func (f *fakeUsers) CreateUser(_ context.Context, u domain.User) (domain.User, error) {
	if _, err := f.GetUserByEmail(context.Background(), u.Email); err == nil {
		return domain.User{}, domain.ErrConflict
	}
	if _, err := f.GetUserBySubject(context.Background(), u.Issuer, u.Subject); err == nil {
		return domain.User{}, domain.ErrConflict
	}
	u.ID, u.CreatedAt = f.id(), time.Now()
	if u.Unit == "" {
		u.Unit = domain.UnitKg
	}
	f.users[u.ID] = u
	return u, nil
}

func (f *fakeUsers) GetUser(_ context.Context, id string) (domain.User, error) {
	u, ok := f.users[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

func (f *fakeUsers) GetUserByEmail(_ context.Context, email string) (domain.User, error) {
	for _, u := range f.users {
		if email != "" && u.Email == email {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

func (f *fakeUsers) GetUserBySubject(_ context.Context, issuer, subject string) (domain.User, error) {
	for _, u := range f.users {
		if subject != "" && u.Issuer == issuer && u.Subject == subject {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

func (f *fakeUsers) UpdateUser(_ context.Context, u domain.User) error {
	old, ok := f.users[u.ID]
	if !ok {
		return domain.ErrNotFound
	}
	old.Name, old.Language, old.Unit, old.Visibility, old.Plates = u.Name, u.Language, u.Unit, u.Visibility, u.Plates
	f.users[u.ID] = old
	return nil
}

func (f *fakeUsers) UpdateSettings(_ context.Context, u domain.User) error {
	old, ok := f.users[u.ID]
	if !ok {
		return domain.ErrNotFound
	}
	old.Plates, old.PushMuted = u.Plates, u.PushMuted
	f.users[u.ID] = old
	return nil
}

func (f *fakeUsers) CreateSession(_ context.Context, s domain.Session) error {
	f.sessions[s.TokenHash] = s
	return nil
}

func (f *fakeUsers) GetSession(_ context.Context, tokenHash string) (domain.Session, error) {
	s, ok := f.sessions[tokenHash]
	if !ok || !s.ExpiresAt.After(time.Now()) {
		return domain.Session{}, domain.ErrNotFound
	}
	return s, nil
}

func (f *fakeUsers) DeleteSession(_ context.Context, tokenHash string) error {
	delete(f.sessions, tokenHash)
	return nil
}

func (f *fakeUsers) DeleteExpiredSessions(context.Context) error {
	for h, s := range f.sessions {
		if !s.ExpiresAt.After(time.Now()) {
			delete(f.sessions, h)
		}
	}
	return nil
}

func (f *fakeUsers) CreateInvite(_ context.Context, i domain.Invite) (domain.Invite, error) {
	i.ID, i.CreatedAt, i.UsedAt = f.id(), time.Now(), nil
	f.invites[i.ID] = i
	return i, nil
}

func (f *fakeUsers) ListInvites(context.Context) ([]domain.Invite, error) {
	out := []domain.Invite{}
	for _, i := range f.invites {
		if i.UsedAt == nil && i.ExpiresAt.After(time.Now()) {
			out = append(out, i)
		}
	}
	slices.SortFunc(out, func(a, b domain.Invite) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (f *fakeUsers) AcceptInvite(ctx context.Context, tokenHash string, u domain.User) (domain.User, error) {
	for id, i := range f.invites {
		if i.TokenHash != tokenHash || i.UsedAt != nil || !i.ExpiresAt.After(time.Now()) {
			continue
		}
		u.Email, u.IsAdmin = i.Email, false
		created, err := f.CreateUser(ctx, u)
		if err != nil {
			return domain.User{}, err
		}
		now := time.Now()
		i.UsedAt = &now
		f.invites[id] = i
		return created, nil
	}
	return domain.User{}, domain.ErrNotFound
}

func (f *fakeUsers) DeleteInvite(_ context.Context, id string) error {
	if _, ok := f.invites[id]; !ok {
		return domain.ErrNotFound
	}
	delete(f.invites, id)
	return nil
}

// fakeHasher "hashes" by prefixing: fast, and enough to tell passwords apart.
type fakeHasher struct{}

func (fakeHasher) Hash(password string) (string, error) { return "hashed:" + password, nil }

func (fakeHasher) Compare(hash, password string) error {
	if !strings.HasPrefix(hash, "hashed:") || hash != "hashed:"+password {
		return errors.New("wrong password")
	}
	return nil
}

func (f *fakeUsers) ListUsers(context.Context) ([]domain.User, error) {
	out := slices.Collect(maps.Values(f.users))
	slices.SortFunc(out, func(a, b domain.User) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

func (f *fakeUsers) SetAdmin(_ context.Context, id string, admin bool) error {
	u, ok := f.users[id]
	if !ok {
		return domain.ErrNotFound
	}
	u.IsAdmin = admin
	f.users[id] = u
	return nil
}

func (f *fakeUsers) LinkSubject(_ context.Context, id, issuer, subject string) error {
	u, ok := f.users[id]
	if !ok {
		return domain.ErrNotFound
	}
	other, err := f.GetUserBySubject(context.Background(), issuer, subject)
	if u.Subject != "" || err == nil && other.Joined() {
		return domain.ErrConflict
	}
	if err == nil {
		delete(f.users, other.ID) // the person kipitid's sync made
	}
	u.Issuer, u.Subject, u.LinkOwed = issuer, subject, true
	f.users[id] = u
	return nil
}

func (f *fakeUsers) OwedLinks(_ context.Context, issuer string) ([]domain.User, error) {
	var out []domain.User
	for _, u := range f.users {
		if u.Issuer == issuer && u.LinkOwed && u.Joined() {
			out = append(out, u)
		}
	}
	slices.SortFunc(out, func(a, b domain.User) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func (f *fakeUsers) SettleLink(_ context.Context, id string) error {
	u, ok := f.users[id]
	if !ok {
		return domain.ErrNotFound
	}
	u.LinkOwed = false
	f.users[id] = u
	return nil
}

func (f *fakeUsers) UnlinkSubject(_ context.Context, id string) error {
	u, ok := f.users[id]
	if !ok {
		return domain.ErrNotFound
	}
	u.Issuer, u.Subject = "", ""
	f.users[id] = u
	return nil
}

func (f *fakeUsers) DropCredentials(_ context.Context, id string) error {
	u := f.users[id]
	u.PasswordHash = ""
	f.users[id] = u
	return nil
}

func (f *fakeUsers) JoinUser(ctx context.Context, id, email string) error {
	u, ok := f.users[id]
	if !ok {
		return domain.ErrNotFound
	}
	if _, err := f.GetUserByEmail(ctx, email); err == nil || u.Joined() {
		return domain.ErrConflict
	}
	u.Email = email
	f.users[id] = u
	return nil
}

func (f *fakeUsers) LeaveUser(_ context.Context, id string) error {
	u, ok := f.users[id]
	if !ok {
		return domain.ErrNotFound
	}
	f.users[id] = domain.User{ID: u.ID, Name: u.Name, Issuer: u.Issuer, Subject: u.Subject, Language: u.Language, Unit: u.Unit,
		Visibility: u.Visibility, CreatedAt: u.CreatedAt}
	for h, sess := range f.sessions {
		if sess.UserID == id {
			delete(f.sessions, h)
		}
	}
	return nil
}

// NotJoinedConnections: the fake keeps no friendships.
func (f *fakeUsers) NotJoinedConnections(context.Context, string) ([]string, error) { return nil, nil }

// fakeKipitid is kipitid as the auth service sees it: what it was sent, and a sync that applies the profile at once.
type fakeKipitid struct {
	users    *fakeUsers
	profiles []domain.ProfileChange
	linked   []string
	calls    []string // "profile <user id>", "linked <user id>", in order
	err      error    // what the calls answer
}

func (k *fakeKipitid) UpdateProfile(_ context.Context, userID string, p domain.ProfileChange) error {
	if k.err != nil {
		return k.err
	}
	k.profiles = append(k.profiles, p)
	k.calls = append(k.calls, "profile "+userID)
	u := k.users.users[userID]
	if p.Name != nil {
		u.Name = *p.Name
	}
	if p.Language != nil {
		u.Language = *p.Language
	}
	if p.Unit != nil {
		u.Unit = *p.Unit
	}
	if p.Visibility != nil {
		u.Visibility = *p.Visibility
	}
	k.users.users[userID] = u
	return nil
}

func (k *fakeKipitid) Linked(_ context.Context, userID string) error {
	k.linked = append(k.linked, userID)
	if k.err == nil {
		k.calls = append(k.calls, "linked "+userID)
	}
	return k.err
}

func (f *fakeUsers) DeleteUser(_ context.Context, id string) error {
	if _, ok := f.users[id]; !ok {
		return domain.ErrNotFound
	}
	delete(f.users, id)
	return nil
}

func (f *fakeUsers) ListSessions(_ context.Context, userID string) ([]domain.Session, error) {
	out := []domain.Session{}
	for _, s := range f.sessions {
		if s.UserID == userID && s.ExpiresAt.After(time.Now()) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b domain.Session) int { return b.LastSeenAt.Compare(a.LastSeenAt) })
	return out, nil
}

func (f *fakeUsers) TouchSession(_ context.Context, tokenHash, userAgent string, at time.Time) error {
	f.touches++
	s, ok := f.sessions[tokenHash]
	if !ok {
		return nil
	}
	s.LastSeenAt = at
	if userAgent != "" {
		s.UserAgent = userAgent
	}
	f.sessions[tokenHash] = s
	return nil
}

func (f *fakeUsers) DeleteUserSession(_ context.Context, userID, tokenHash string) error {
	if s, ok := f.sessions[tokenHash]; ok && s.UserID == userID {
		delete(f.sessions, tokenHash)
	}
	return nil
}

func (f *fakeUsers) DeleteOtherSessions(_ context.Context, userID, keep string) error {
	for h, s := range f.sessions {
		if s.UserID == userID && h != keep {
			delete(f.sessions, h)
		}
	}
	return nil
}

// fakePasskeys keeps passkeys in memory, like the SQLite store.
type fakePasskeys struct {
	list []domain.Passkey
	n    int
}

func (f *fakePasskeys) ListPasskeys(_ context.Context, userID string) ([]domain.Passkey, error) {
	out := []domain.Passkey{}
	for _, p := range f.list {
		if p.UserID == userID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *fakePasskeys) CreatePasskey(_ context.Context, p domain.Passkey) (domain.Passkey, error) {
	f.n++
	p.ID, p.CreatedAt = fmt.Sprintf("p%d", f.n), time.Now()
	f.list = append(f.list, p)
	return p, nil
}

func (f *fakePasskeys) GetPasskeyByCredentialID(_ context.Context, credentialID string) (domain.Passkey, error) {
	for _, p := range f.list {
		if p.CredentialID == credentialID {
			return p, nil
		}
	}
	return domain.Passkey{}, domain.ErrNotFound
}

func (f *fakePasskeys) PasskeyUsed(_ context.Context, id, credential string, at time.Time) error {
	for i, p := range f.list {
		if p.ID == id {
			f.list[i].Credential, f.list[i].LastUsedAt = credential, at
		}
	}
	return nil
}

func (f *fakePasskeys) DeletePasskey(_ context.Context, userID, id string) error {
	for i, p := range f.list {
		if p.ID == id && p.UserID == userID {
			f.list = slices.Delete(f.list, i, i+1)
			return nil
		}
	}
	return domain.ErrNotFound
}

// fakeVerifier accepts the answer "ok" to a registration, and a sign-in answer naming a passkey's credential ID.
type fakeVerifier struct{ n int }

func (v *fakeVerifier) BeginRegistration(u domain.User, _ []domain.Passkey) (any, []byte, error) {
	return map[string]string{"user": u.ID}, []byte("register " + u.ID), nil
}

func (v *fakeVerifier) FinishRegistration(u domain.User, _ []domain.Passkey, state, response []byte) (domain.Passkey, error) {
	if string(state) != "register "+u.ID || string(response) != "ok" {
		return domain.Passkey{}, errors.New("refused")
	}
	v.n++
	return domain.Passkey{UserID: u.ID, CredentialID: fmt.Sprintf("cred%d", v.n), Credential: "count 0"}, nil
}

func (v *fakeVerifier) BeginLogin() (any, []byte, error) {
	return map[string]string{}, []byte("login"), nil
}

func (v *fakeVerifier) FinishLogin(state, response []byte, find func(string) (domain.Passkey, error)) (domain.Passkey, error) {
	if string(state) != "login" {
		return domain.Passkey{}, errors.New("not a sign-in")
	}
	p, err := find(string(response))
	p.Credential = "count 1"
	return p, err
}

func (f *fakeUsers) CreatePasswordReset(_ context.Context, r domain.PasswordReset) error {
	for h, x := range f.resets {
		if x.UserID == r.UserID {
			delete(f.resets, h)
		}
	}
	f.resets[r.TokenHash] = r
	return nil
}

func (f *fakeUsers) TakePasswordReset(_ context.Context, tokenHash string) (string, error) {
	r, ok := f.resets[tokenHash]
	delete(f.resets, tokenHash)
	if !ok || !r.ExpiresAt.After(time.Now()) {
		return "", domain.ErrNotFound
	}
	return r.UserID, nil
}

func (f *fakeUsers) SetPassword(_ context.Context, userID, hash string) error {
	u, ok := f.users[userID]
	if !ok {
		return domain.ErrNotFound
	}
	u.PasswordHash = hash
	f.users[userID] = u
	return nil
}

// fakeMailer keeps what it sends, or fails.
type fakeMailer struct {
	mu   sync.Mutex
	sent []domain.Mail
	fail bool
}

func (m *fakeMailer) Send(_ context.Context, mail domain.Mail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return errors.New("smtp: down")
	}
	m.sent = append(m.sent, mail)
	return nil
}
