package main

// AI agents: connecting one by signing in, and what its tools read and add. The MCP SDK's own client calls them.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

const (
	localURL      = "http://localhost"
	agentRedirect = "http://localhost:7/callback"
	agentVerifier = "a-verifier-of-at-least-forty-three-characters-0123"
)

// agentHost serves the document an agent describes itself with, on this machine: only an app at localhost fetches it.
func agentHost(t *testing.T) (clientID string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "http://" + r.Host + "/client.json", "client_name": "Test agent",
			"redirect_uris": []string{"http://localhost/callback"}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/client.json"
}

// atLocalhost serves a's database at localhost, with set too.
func (a *testApp) atLocalhost(t *testing.T, set func(*config.Config)) *testApp {
	return a.restarted(t, func(c *config.Config) { set(c); c.AppURL = localURL })
}

// at is c, with its session, on another server of the same database.
func (c *client) at(app *testApp) *client {
	moved := app.client(c.t)
	moved.http.Jar = c.http.Jar
	if c.base == appURL {
		moved.base = appURL
	}
	return moved
}

type agentTokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string
}

// connectAgent has c let an agent in with scopes, and is the tokens the agent gets.
func connectAgent(t *testing.T, c *client, clientID string, scopes ...string) agentTokens {
	t.Helper()
	sum := sha256.Sum256([]byte(agentVerifier))
	ask := map[string]string{"response_type": "code", "client_id": clientID, "redirect_uri": agentRedirect, "state": "st", "scope": "read write",
		"resource": localURL + "/mcp", "code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256"}
	var consent struct {
		Name   string
		Scopes []string
	}
	want(t, "consent", c.do("POST", "/api/me/agents/consent", ask, &consent), http.StatusOK)
	if consent.Name != "Test agent" || !slices.Equal(consent.Scopes, []string{"read", "write"}) {
		t.Fatalf("consent %+v", consent)
	}
	var to struct{ Redirect string }
	want(t, "allow", c.do("POST", "/api/me/agents", map[string]any{"request": ask, "scopes": scopes}, &to), http.StatusOK)
	back, err := url.Parse(to.Redirect)
	if err != nil || !strings.HasPrefix(to.Redirect, agentRedirect+"?") || back.Query().Get("state") != "st" || back.Query().Get("iss") != localURL {
		t.Fatalf("back to the agent at %q", to.Redirect)
	}
	return trade(t, c.base, url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {back.Query().Get("code")},
		"redirect_uri": {agentRedirect}, "code_verifier": {agentVerifier}, "resource": {localURL + "/mcp"}}, c.http)
}

// trade gets tokens for a code or a refresh token.
func trade(t *testing.T, base string, form url.Values, by *http.Client) agentTokens {
	t.Helper()
	res, err := by.PostForm(base+"/api/auth/agents/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out agentTokens
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("tokens: %d %v", res.StatusCode, err)
	}
	return out
}

// bearer sends an agent's token with every request.
type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func dial(app *testApp, token string) (*mcp.ClientSession, error) {
	return mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(),
		&mcp.StreamableClientTransport{Endpoint: app.url + "/mcp", HTTPClient: &http.Client{Transport: bearer(token)}, DisableStandaloneSSE: true}, nil)
}

// mcpClient is an agent talking to the app's tools with its token.
type mcpClient struct {
	t *testing.T
	s *mcp.ClientSession
}

func (a *testApp) agent(t *testing.T, token string) mcpClient {
	t.Helper()
	s, err := dial(a, token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return mcpClient{t, s}
}

func (c mcpClient) tools() []string {
	c.t.Helper()
	res, err := c.s.ListTools(c.t.Context(), nil)
	if err != nil {
		c.t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func (c mcpClient) result(tool string, in map[string]any) *mcp.CallToolResult {
	c.t.Helper()
	res, err := c.s.CallTool(c.t.Context(), &mcp.CallToolParams{Name: tool, Arguments: in})
	if err != nil {
		c.t.Fatalf("%s: %v", tool, err)
	}
	return res
}

// call calls a tool and decodes what it answers.
func (c mcpClient) call(tool string, in map[string]any, out any) {
	c.t.Helper()
	res := c.result(tool, in)
	if res.IsError {
		c.t.Fatalf("%s: %s", tool, said(res))
	}
	reflect.ValueOf(out).Elem().SetZero() // a field left out isn't the last call's
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, out); err != nil {
		c.t.Fatalf("%s: %v: %s", tool, err, raw)
	}
}

// refused checks that a tool refuses, saying part.
func (c mcpClient) refused(tool string, in map[string]any, part string) {
	c.t.Helper()
	if res := c.result(tool, in); !res.IsError || !strings.Contains(said(res), part) {
		c.t.Errorf("%s %v: error %v, %q; want %q", tool, in, res.IsError, said(res), part)
	}
}

func said(res *mcp.CallToolResult) string {
	var out strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			out.WriteString(t.Text)
		}
	}
	return out.String()
}

type toolSet struct {
	Type                   string
	WeightKg, RPE          *float64
	Reps, RepsMin, RepsMax *int
	DurationS, DistanceM   *int
}

type toolExercise struct {
	ExerciseID, Name, Superset, Notes string
	RestS                             *int
	Sets                              []toolSet
}

type toolRecord struct {
	ExerciseID, Kind, Unit, WorkoutID string
	Value, Previous                   float64
}

type toolRoutine struct {
	ID, Name, Notes, FolderID, Unit string
	Exercises                       []toolExercise
}

// kgs are the weights of sets, in order; -1 for a set without one.
func kgs(sets []toolSet) []float64 {
	var out []float64
	for _, s := range sets {
		if s.WeightKg == nil {
			out = append(out, -1)
		} else {
			out = append(out, *s.WeightKg)
		}
	}
	return out
}

// agentWorld is a server at localhost with Ana and Bo, friends, and what an agent connects with.
func agentWorld(t *testing.T) (app *testApp, ana, bo *client, agent string) {
	t.Helper()
	first := newTestApp(t, nil)
	adm := first.setUp(t)
	app = first.atLocalhost(t, func(*config.Config) {})
	ana, bo = first.join(t, adm, "ana@kipitfit.test", "Ana").at(app), first.join(t, adm, "bo@kipitfit.test", "Bo").at(app)
	var anas, bos user
	ana.do("GET", "/api/me", nil, &anas)
	bo.do("GET", "/api/me", nil, &bos)
	want(t, "ask", bo.do("PUT", "/api/social/friends/"+anas.ID, nil, nil), http.StatusOK)
	want(t, "accept", ana.do("PUT", "/api/social/friends/"+bos.ID, nil, nil), http.StatusOK)
	return app, ana, bo, agentHost(t)
}

// Ana connects an agent: it reads her training. Bo's reads his alone, not what Ana shares with him, and once
// disconnected Ana's reaches nothing.
func TestJourneyAgentReads(t *testing.T) {
	app, ana, bo, agent := agentWorld(t)
	if _, err := dial(app, "guess"); err == nil {
		t.Fatal("a made-up token connects")
	}
	tokens := connectAgent(t, ana, agent, "read", "write")
	tokens = trade(t, app.url, url.Values{"grant_type": {"refresh_token"}, "client_id": {agent}, "refresh_token": {tokens.Refresh}}, http.DefaultClient)
	c := app.agent(t, tokens.Access)

	var found struct {
		Exercises []exercise
		Total     int
	}
	c.call("search_exercises", map[string]any{"query": "SQUAT barbell", "muscle": "quadriceps", "equipment": "barbell"}, &found)
	squat := libraryExercise(t, ana, "Barbell Squat")
	if !slices.ContainsFunc(found.Exercises, func(e exercise) bool {
		return e.ID == squat.ID && e.Kind == "weight_reps"
	}) || found.Total != len(found.Exercises) {
		t.Fatalf("found %+v", found)
	}
	c.call("search_exercises", nil, &found)
	if len(found.Exercises) != 50 || found.Total < 800 {
		t.Errorf("all: %d of %d", len(found.Exercises), found.Total)
	}
	c.refused("search_exercises", map[string]any{"muscle": "wings"}, "unknown muscle")
	var sled exercise
	want(t, "her exercise", ana.do("POST", "/api/exercises", map[string]any{"name": "Écarté maison", "kind": "weight_reps", "primaryMuscles": []string{"chest"}}, &sled), http.StatusCreated)
	c.call("search_exercises", map[string]any{"query": "ecarte"}, &found)
	if !slices.ContainsFunc(found.Exercises, func(e exercise) bool {
		return e.ID == sled.ID && e.Custom
	}) {
		t.Errorf("her own exercise isn't found: %+v", found)
	}

	day := time.Date(2026, 11, 2, 18, 0, 0, 0, time.UTC)
	light, heavy := ids.New(), ids.New()
	finish(t, ana, light, "", squat.ID, day, set(100000, 5))
	hard := set(102500, 5)
	hard["rpe"] = 8.5
	finish(t, ana, heavy, "", squat.ID, day.AddDate(0, 0, 2), map[string]any{"type": "warmup", "weightG": 40000, "reps": 10}, hard)
	var list struct {
		Unit, Next string
		Workouts   []struct {
			ID, StartedAt string
			VolumeKg      float64
			Exercises     []struct {
				Name string
				Sets int
			}
		}
	}
	c.call("list_workouts", nil, &list)
	if len(list.Workouts) != 2 || list.Unit != "kg" || list.Next != "" || list.Workouts[0].ID != heavy || list.Workouts[0].StartedAt != "2026-11-04T18:00:00Z" ||
		list.Workouts[0].VolumeKg != 512.5 || fmt.Sprint(list.Workouts[0].Exercises) != "[{Barbell Squat 2}]" {
		t.Fatalf("workouts %+v", list)
	}
	c.call("list_workouts", map[string]any{"after": heavy}, &list)
	if len(list.Workouts) != 1 || list.Workouts[0].ID != light {
		t.Errorf("after the newest: %+v", list)
	}
	var w struct {
		Title     string
		Exercises []toolExercise
		Records   []toolRecord
	}
	c.call("get_workout", map[string]any{"id": heavy}, &w)
	if w.Title != "Legs" || len(w.Exercises) != 1 || !slices.Equal(kgs(w.Exercises[0].Sets), []float64{40, 102.5}) || *w.Exercises[0].Sets[1].RPE != 8.5 ||
		!slices.Contains(w.Records, toolRecord{squat.ID, "weight", "kg", heavy, 102.5, 100}) {
		t.Fatalf("workout %+v", w)
	}

	var p struct {
		Name       string
		Records    []toolRecord
		RepRecords []struct {
			Reps     int
			WeightKg float64
		}
		Sessions []struct {
			WorkoutID string
			E1RMKg    float64
			Sets      []toolSet
		}
		Next string
	}
	c.call("get_exercise_progress", map[string]any{"id": squat.ID}, &p)
	if p.Name != "Barbell Squat" || len(p.Sessions) != 2 || p.Sessions[0].WorkoutID != heavy || p.Sessions[1].E1RMKg != 116.667 || len(p.RepRecords) != 5 ||
		!slices.Contains(p.Records, toolRecord{"", "reps", "reps", light, 5, 0}) {
		t.Fatalf("progress %+v", p)
	}
	c.refused("get_exercise_progress", map[string]any{"id": squat.ID, "after": "nope"}, "unknown after")

	// Bo may see Ana's workouts in the app; his agent may not.
	want(t, "Bo sees it", bo.do("GET", "/api/workouts/"+heavy, nil, nil), http.StatusOK)
	bos := app.agent(t, connectAgent(t, bo, agent, "read").Access)
	if got := bos.tools(); len(got) != 7 || slices.ContainsFunc(got, func(n string) bool {
		return !strings.HasPrefix(n, "get") && !strings.HasPrefix(n, "list") && !strings.HasPrefix(n, "search")
	}) {
		t.Errorf("granted to read, tools = %v", got)
	}
	if _, err := bos.s.CallTool(t.Context(), &mcp.CallToolParams{Name: "add_measurement", Arguments: map[string]any{"kind": "weight", "value": 80, "date": "2026-11-02"}}); err == nil {
		t.Error("granted to read, it writes")
	}
	bos.refused("get_workout", map[string]any{"id": heavy}, "no such workout")
	bos.refused("get_workout", map[string]any{"id": "nope"}, "no such workout")
	bos.refused("get_exercise_progress", map[string]any{"id": sled.ID}, "no such exercise")
	for _, in := range []map[string]any{nil, {"after": heavy}} {
		if bos.call("list_workouts", in, &list); len(list.Workouts) != 0 {
			t.Errorf("Bo's agent lists %+v", list)
		}
	}

	var agents []struct{ ID, Name string }
	want(t, "agents", ana.do("GET", "/api/me/agents", nil, &agents), http.StatusOK)
	if len(agents) != 1 || agents[0].Name != "Test agent" {
		t.Fatalf("agents %+v", agents)
	}
	want(t, "bo disconnects it", bo.do("DELETE", "/api/me/agents/"+agents[0].ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "disconnect", ana.do("DELETE", "/api/me/agents/"+agents[0].ID, nil, nil), http.StatusNoContent)
	if _, err := dial(app, tokens.Access); err == nil {
		t.Error("disconnected, it still connects")
	}
}

// Whatever ends a person's sessions ends their agents: a new password here, a sign-out everywhere or a ban at kipitid.
func TestJourneyAgentEndsWithSessions(t *testing.T) {
	agent := agentHost(t)
	ends := func(t *testing.T, app *testApp, c *client, what string, end func()) {
		t.Helper()
		token := connectAgent(t, c, agent, "read").Access
		app.agent(t, token)
		end()
		if _, err := dial(app, token); err == nil {
			t.Errorf("after %s, the agent still connects", what)
		}
	}

	first := newTestApp(t, nil)
	adm := first.setUp(t)
	app := first.atLocalhost(t, func(*config.Config) {})
	ana := first.join(t, adm, "ana@kipitfit.test", "Ana").at(app)
	ends(t, app, ana, "a new password", func() {
		want(t, "password", ana.do("PUT", "/api/me/password", map[string]string{"currentPassword": password, "password": "another good password"}, nil), http.StatusNoContent)
	})

	k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
	set := withOIDC(k.Provider, false)
	w := connectTo(t, k, newTestAppWith(t, nil, set))
	cy := w.signIn("sub-cy", "Cy")
	local := w.app.atLocalhost(t, set)
	pull := func() {
		if err := local.sync(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	ends(t, local, cy.at(local), "a sign-out everywhere", func() { k.SignOutEverywhere("sub-cy"); pull() })
	cy = w.signInFrom(&clienttest.User{Subject: "sub-cy"})
	ends(t, local, cy.at(local), "a ban", func() { k.SetUser(kipitid.User{Subject: "sub-cy", Name: "Cy", Banned: true}); pull() })
}
