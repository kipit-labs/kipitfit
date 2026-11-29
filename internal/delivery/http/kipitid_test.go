package http

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// kipitid down, or refusing a change, is a 503 to try again; the journeys run the rest connected.
func TestKipitidFailures(t *testing.T) {
	a := newAPI(t)
	for name, err := range map[string]error{
		"down":          fmt.Errorf("add friend: %w", client.ErrUnavailable),
		"refused":       &client.APIError{Status: http.StatusForbidden, Code: "user_banned"},
		"a profile not": domain.ErrKipitid,
	} {
		w := httptest.NewRecorder()
		a.fail(w, err)
		if w.Code != http.StatusServiceUnavailable || code(t, w) != "kipitid_failed" {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}

// My connections not on kipitfit yet: none without kipitid.
func TestNotJoinedAPI(t *testing.T) {
	a := newAPI(t)
	admin, _ := twoSessions(t, a)
	if w := do(a, "GET", "/api/people/not-joined", "", admin, ""); w.Code != http.StatusOK || w.Body.String() != "[]\n" {
		t.Errorf("not joined: %d %s", w.Code, w.Body)
	}
}
