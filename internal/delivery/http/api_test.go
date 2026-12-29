package http

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountstest"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/exercisedb"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/importer"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/media"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/ogimage"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/exports"
	"github.com/kipit-labs/kipitfit/internal/usecase/imports"
	"github.com/kipit-labs/kipitfit/internal/usecase/library"
	"github.com/kipit-labs/kipitfit/internal/usecase/measurements"
	"github.com/kipit-labs/kipitfit/internal/usecase/programs"
	"github.com/kipit-labs/kipitfit/internal/usecase/push"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
	"github.com/kipit-labs/kipitfit/internal/usecase/routines"
	"github.com/kipit-labs/kipitfit/internal/usecase/users"
	"github.com/kipit-labs/kipitfit/internal/usecase/workouts"
	"github.com/kipit-labs/kipitid/accounts/passkeys"
	"github.com/kipit-labs/kipitid/accounts/security"
)

func newAPI(t *testing.T) *API {
	t.Helper()
	a, _ := newAPIMedia(t)
	return a
}

// noPush stands in for the push services: what pushes are sent is the journeys' business.
type noPush struct{}

func (noPush) NewVAPID() (domain.VAPID, error) {
	return domain.VAPID{PublicKey: "BPublicKey", PrivateKey: "private"}, nil
}
func (noPush) Send(context.Context, domain.VAPID, string, domain.PushSubscription, domain.PushMessage) error {
	return nil
}

// newAPIMedia is newAPI with an in-memory media bucket.
func newAPIMedia(t *testing.T) (*API, *media.Memory) {
	t.Helper()
	return newAPIWith(t, func(*config.Config) {})
}

// stores are the test APIs' stores, for the helpers making accounts without the routes.
var stores sync.Map // *API → *sqlite.Store

// newAPIWith is newAPIMedia with set changing the config.
func newAPIWith(t *testing.T, set func(*config.Config)) (*API, *media.Memory) {
	t.Helper()
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "kipitfit.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cfg := config.Config{SetupToken: "setup", AppURL: "http://example.com"}
	set(&cfg)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := media.NewMemory()
	pk, err := passkeys.New(cfg.AppURL, "kipitfit")
	if err != nil {
		t.Fatal(err)
	}
	opts := accounts.Options[domain.User]{Account: func(u *domain.User) *accounts.Account { return &u.Account },
		Hasher: security.NewBcryptHasher(4), Log: log, NewID: ids.New, Name: "kipitfit", SetupToken: cfg.SetupToken,
		AppURL: cfg.AppURL, Registration: cfg.RegistrationEnabled, LocalOff: cfg.LocalLoginOff, Passkeys: pk}
	if cfg.OIDCIssuer != "" {
		opts.Home = &accounts.Provider{Name: "kipitid", Issuer: cfg.OIDCIssuer}
	}
	acc := accounts.New[domain.User](users.Repo{AccountRepository: st}, opts)
	if err := acc.InitAuth(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(acc.Wait)
	ex := exercises.NewService(st)
	rec := records.NewService(st, st, ex)
	ps := push.NewService(st, st, st, noPush{}, cfg.AppURL, log)
	soc := social.NewService(push.Friendships{Repo: st, Push: ps}, time.Now)
	inter := social.NewInteractions(soc, push.Interactions{InteractionRepo: st, Push: ps, Workouts: st})
	wk := workouts.NewService(st, st, st, ogimage.Renderer{}, ex, rec, soc, inter)
	rt, ms := routines.NewService(st, ex, wk), measurements.NewService(st)
	a := New(Services{Accounts: acc, Users: users.NewService(st, false), Exercises: ex,
		Exports: exports.NewService(st, importer.Writer{}, ex, rt, programs.NewService(st, rt), ms), Imports: imports.NewService(importer.Parser{}, st, st, ex, wk),
		Records: rec, Library: library.NewService(st, st, exercisedb.Dataset{}, m, log), Measurements: ms, Push: ps,
		Programs: programs.NewService(st, rt), Routines: rt, Social: soc, Interactions: inter, Workouts: wk}, cfg, log)
	stores.Store(a, st)
	return a, m
}

// member makes an account with email and name, as an invite would, and returns its session cookie.
func member(t *testing.T, a *API, email, name string) string {
	t.Helper()
	st, _ := stores.Load(a)
	u, err := st.(*sqlite.Store).CreateUser(context.Background(), domain.User{Account: accounts.Account{Email: email, Name: name,
		PasswordHash: "unused"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := accounts.WithClient(context.Background(), accounts.Client{IP: "192.0.2.1"})
	token, err := a.accounts.NewSession(ctx, u.ID, []string{"pwd"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return token
}

const sessionCookie = "kipitfit_session"

// do sends a request as from http://example.com (httptest's host).
func do(a *API, method, path, body, cookie, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

func code(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var e apiError
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	return e.Code
}

func session(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	t.Fatalf("no session cookie: %d %s", w.Code, w.Body)
	return ""
}

func TestSameOrigin(t *testing.T) {
	a := newAPI(t)
	login := `{"email":"a@b.c","password":"whatever12"}`
	if w := do(a, "POST", "/api/auth/login", login, "", "https://evil.example"); w.Code != http.StatusForbidden || code(t, w) != "cross_origin" {
		t.Fatalf("cross-origin POST: %d %s", w.Code, w.Body)
	}
	if w := do(a, "POST", "/api/auth/login", login, "", "http://example.com"); w.Code == http.StatusForbidden {
		t.Fatalf("same-origin POST refused: %s", w.Body)
	}
	if w := do(a, "POST", "/api/auth/login", login, "", ""); w.Code == http.StatusForbidden {
		t.Fatalf("POST without Origin refused: %s", w.Body)
	}
	if w := do(a, "GET", "/api/health", "", "", "https://evil.example"); w.Code != http.StatusNoContent {
		t.Fatalf("cross-origin GET: %d", w.Code)
	}
}

func TestAuth(t *testing.T) {
	a := newAPI(t)
	for _, route := range []string{"GET /api/me", "GET /api/routines", "GET /api/nope"} {
		method, path, _ := strings.Cut(route, " ")
		if w := do(a, method, path, "", "", ""); w.Code != http.StatusUnauthorized || code(t, w) != "signed_out" {
			t.Errorf("%s signed out: %d %s", route, w.Code, w.Body)
		}
	}
	if w := do(a, "GET", "/api/me", "", "forged", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("forged session: %d", w.Code)
	}

	w := do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","name":"Admin","password":"correct horse"}`, "", "")
	if w.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", w.Code, w.Body)
	}
	admin := session(t, w)
	if w := do(a, "GET", "/api/me", "", admin, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"groups":["admin"]`) ||
		!strings.Contains(w.Body.String(), `"unit":"kg"`) {
		t.Fatalf("me: %d %s", w.Code, w.Body)
	}
	accountstest.NoSecrets(t, domain.User{Account: accounts.Account{ID: "u", Email: "a@b.c", PasswordHash: "$2a$hash", TOTPSecret: "sealed"},
		SessionsRevokedAt: new(time.Time)}, "SessionsRevokedAt", "KipitidBanned")

	friend := member(t, a, "friend@b.c", "Friend")
	if w := do(a, "PATCH", "/api/me", `{"unit":"st"}`, friend, ""); w.Code != http.StatusBadRequest || code(t, w) != "invalid_unit" {
		t.Fatalf("bad unit: %d %s", w.Code, w.Body)
	}
	if w := do(a, "PATCH", "/api/me", `{"bogus":1}`, friend, ""); code(t, w) != "invalid_body" {
		t.Fatalf("unknown field: %d %s", w.Code, w.Body)
	}
	if w := do(a, "PATCH", "/api/me", `{"name":"Fred","unit":"lb"}`, friend, ""); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"name":"Fred"`) || !strings.Contains(w.Body.String(), `"unit":"lb"`) {
		t.Fatalf("update me: %d %s", w.Code, w.Body)
	}
}

// TestErrorCodesTranslated checks every error code of kipitfit's own, and the social rules', has a message in each web
// catalog. The accounts module's (accounts.Codes, accountshttp.Codes) and the provider's sign-in's (client.Codes) are
// the @kipit-labs/accounts package's to translate.
func TestErrorCodesTranslated(t *testing.T) {
	for _, lang := range []string{"en", "fr"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "locales", lang+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var cat struct{ Errors map[string]string }
		if err := json.Unmarshal(raw, &cat); err != nil {
			t.Fatalf("%s.json: %v", lang, err)
		}
		for _, c := range slices.Concat(domain.Codes, social.Codes, apiCodes) {
			if cat.Errors[c] == "" {
				t.Errorf("%s.json: missing errors.%s", lang, c)
			}
		}
	}
}

// TestExerciseLabelsTranslated checks every exercise enum value the API can
// return has a label in each web catalog; the web looks them up dynamically.
func TestExerciseLabelsTranslated(t *testing.T) {
	enums := map[string][]string{"categories": domain.Categories, "equipment": domain.Equipment, "muscles": domain.Muscles, "levels": domain.Levels}
	for _, k := range domain.Kinds {
		enums["kinds"] = append(enums["kinds"], string(k))
	}
	for _, lang := range []string{"en", "fr"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "locales", lang+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var cat struct{ Exercises map[string]json.RawMessage }
		if err := json.Unmarshal(raw, &cat); err != nil {
			t.Fatalf("%s.json: %v", lang, err)
		}
		for group, values := range enums {
			var labels map[string]string
			_ = json.Unmarshal(cat.Exercises[group], &labels)
			for _, v := range values {
				if labels[v] == "" {
					t.Errorf("%s.json: missing exercises.%s.%s", lang, group, v)
				}
			}
		}
	}
}

func TestRealIP(t *testing.T) {
	cluster := []netip.Prefix{netip.MustParsePrefix("10.42.0.0/16")}
	tests := []struct {
		name    string
		header  string
		remote  string
		headers map[string][]string
		want    string
	}{
		{"no header configured keeps the socket", "", "1.2.3.4:5", map[string][]string{"CF-Connecting-IP": {"6.6.6.6"}}, "1.2.3.4:5"},
		{"trusted proxy's header", "CF-Connecting-IP", "10.42.0.5:1234", map[string][]string{"CF-Connecting-IP": {"1.1.1.1"}}, "1.1.1.1"},
		{"untrusted peer cannot pick its IP", "CF-Connecting-IP", "8.8.8.8:1234", map[string][]string{"CF-Connecting-IP": {"1.1.1.1"}}, "8.8.8.8:1234"},
		{"invalid header keeps the socket", "CF-Connecting-IP", "10.42.0.5:1234", map[string][]string{"CF-Connecting-IP": {"nope"}}, "10.42.0.5:1234"},
		{"repeated single-value header rejected", "X-Real-IP", "10.42.0.5:1234", map[string][]string{"X-Real-IP": {"1.1.1.1", "2.2.2.2"}}, "10.42.0.5:1234"},
		{"forwarded-for takes the hop before the proxies", "X-Forwarded-For", "10.42.0.5:1234",
			map[string][]string{"X-Forwarded-For": {"6.6.6.6, 1.1.1.1, 10.42.0.9"}}, "1.1.1.1"},
		{"forwarded-for with only proxies", "X-Forwarded-For", "10.42.0.5:1234",
			map[string][]string{"X-Forwarded-For": {"10.42.0.8"}}, "10.42.0.5:1234"},
		{"forwarded-for with garbage", "X-Forwarded-For", "10.42.0.5:1234",
			map[string][]string{"X-Forwarded-For": {"1.1.1.1, junk"}}, "10.42.0.5:1234"},
		{"IPv4-mapped peer is trusted", "CF-Connecting-IP", "[::ffff:10.42.0.5]:1234", map[string][]string{"CF-Connecting-IP": {"1.1.1.1"}}, "1.1.1.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remote
			for k, vs := range tt.headers {
				for _, v := range vs {
					r.Header.Add(k, v)
				}
			}
			var got string
			RealIP(tt.header, cluster)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = r.RemoteAddr
			})).ServeHTTP(httptest.NewRecorder(), r)
			if got != tt.want {
				t.Errorf("RemoteAddr = %q, want %q", got, tt.want)
			}
		})
	}
}
