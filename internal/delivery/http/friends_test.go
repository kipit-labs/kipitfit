package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// A friend request, accepted from the other side, opens a friends-only
// workout; profiles never show an email.
func TestFriendsAPI(t *testing.T) {
	a := newAPI(t)
	admin, friend := twoSessions(t, a)
	var me, them struct{ ID string }
	_ = json.Unmarshal(do(a, "GET", "/api/me", "", admin, "").Body.Bytes(), &me)
	_ = json.Unmarshal(do(a, "GET", "/api/me", "", friend, "").Body.Bytes(), &them)

	if w := do(a, "PUT", "/api/social/friends/"+me.ID, "", admin, ""); w.Code != http.StatusBadRequest || code(t, w) != "self_friend" {
		t.Errorf("befriend yourself: %d %s", w.Code, w.Body)
	}
	if w := do(a, "PUT", "/api/friends/nobody", "", admin, ""); w.Code != http.StatusNotFound {
		t.Errorf("befriend nobody: %d %s", w.Code, w.Body)
	}
	if w := do(a, "PUT", "/api/social/friends/"+them.ID, "", admin, ""); w.Code != http.StatusOK || w.Body.String() != `{"relation":"outgoing"}`+"\n" {
		t.Fatalf("request: %d %s", w.Code, w.Body)
	}
	w := do(a, "GET", "/api/social/people/"+me.ID, "", friend, "")
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "@") ||
		w.Body.String() != `{"user":{"id":"`+me.ID+`","name":"Admin","joined":true},"visibility":"friends","relation":"incoming","canView":false}`+"\n" {
		t.Errorf("profile: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/social/people/nobody", "", friend, ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown profile: %d %s", w.Code, w.Body)
	}

	var ex struct{ ID string }
	_ = json.Unmarshal(do(a, "POST", "/api/exercises", `{"name":"Landmine Press","kind":"weight_reps","primaryMuscles":["shoulders"]}`, admin, "").Body.Bytes(), &ex)
	const id = "01JDZ0000000000000000000AA"
	body := `{"title":"Push","startedAt":"2026-11-20T18:00:00Z","endedAt":"2026-11-20T19:00:00Z","exercises":[{"exerciseId":"` + ex.ID +
		`","sets":[{"type":"normal","weightG":50000,"reps":5}]}]}`
	if w := do(a, "PUT", "/api/workouts/"+id, body, admin, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"visibility":""`) {
		t.Fatalf("put workout: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/workouts/"+id, "", friend, ""); w.Code != http.StatusNotFound {
		t.Errorf("before accepting: %d %s", w.Code, w.Body)
	}

	if w := do(a, "PUT", "/api/social/friends/"+me.ID, "", friend, ""); w.Body.String() != `{"relation":"friends"}`+"\n" {
		t.Fatalf("accept: %d %s", w.Code, w.Body)
	}
	w = do(a, "GET", "/api/social/connections", "", admin, "")
	if w.Body.String() != `{"friends":[{"id":"`+them.ID+`","name":"Friend","joined":true}],"incoming":[],"outgoing":[]}`+"\n" {
		t.Errorf("friends: %d %s", w.Code, w.Body)
	}
	w = do(a, "GET", "/api/workouts/"+id, "", friend, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"owner":{"id":"`+me.ID+`","name":"Admin","joined":true}`) {
		t.Errorf("friend's workout: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/users/"+me.ID+"/workouts", "", friend, ""); !strings.Contains(w.Body.String(), `"id":"`+id+`"`) {
		t.Errorf("friend's history: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/feed", "", friend, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"id":"`+id+`"`) {
		t.Errorf("friend's feed: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/feed", "", admin, ""); w.Body.String() != `{"workouts":[]}`+"\n" {
		t.Errorf("my own workout in my feed: %s", w.Body)
	}
	if w := do(a, "DELETE", "/api/workouts/"+id, "", friend, ""); w.Code != http.StatusNotFound {
		t.Errorf("friend deletes: %d %s", w.Code, w.Body)
	}

	// Kudos and comments from the friend.
	if w := do(a, "PUT", "/api/workouts/"+id+"/kudos", "", friend, ""); w.Code != http.StatusNoContent {
		t.Errorf("kudos: %d %s", w.Code, w.Body)
	}
	if w := do(a, "POST", "/api/workouts/"+id+"/comments", `{"body":" "}`, friend, ""); w.Code != http.StatusBadRequest || code(t, w) != "comment_empty" {
		t.Errorf("blank comment: %d %s", w.Code, w.Body)
	}
	w = do(a, "POST", "/api/workouts/"+id+"/comments", `{"body":"Strong!"}`, friend, "")
	var comment struct{ ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &comment)
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"author":{"id":"`+them.ID+`","name":"Friend"},"body":"Strong!"`) {
		t.Errorf("comment: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/workouts/"+id, "", admin, ""); !strings.Contains(w.Body.String(), `"kudos":1,"comments":1,"kudoed":false`) {
		t.Errorf("counts: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/workouts/"+id+"/comments", "", admin, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Strong!") {
		t.Errorf("comments: %d %s", w.Code, w.Body)
	}
	if w := do(a, "DELETE", "/api/workouts/"+id+"/comments/"+comment.ID, "", admin, ""); w.Code != http.StatusNoContent {
		t.Errorf("owner deletes the comment: %d %s", w.Code, w.Body)
	}
	if w := do(a, "DELETE", "/api/workouts/"+id+"/comments/"+comment.ID, "", admin, ""); w.Code != http.StatusNotFound {
		t.Errorf("delete the comment twice: %d %s", w.Code, w.Body)
	}
	if w := do(a, "POST", "/api/workouts/"+id+"/comments", `{"body":`, friend, ""); w.Code != http.StatusBadRequest || code(t, w) != "invalid_body" {
		t.Errorf("malformed comment: %d %s", w.Code, w.Body)
	}
	if w := do(a, "DELETE", "/api/workouts/"+id+"/kudos", "", friend, ""); w.Code != http.StatusNoContent {
		t.Errorf("take kudos back: %d %s", w.Code, w.Body)
	}

	// Private: the friend no longer sees it.
	if w := do(a, "PATCH", "/api/me", `{"visibility":"everyone"}`, admin, ""); code(t, w) != "visibility_invalid" {
		t.Errorf("bad visibility: %d %s", w.Code, w.Body)
	}
	if w := do(a, "PATCH", "/api/me", `{"visibility":"private"}`, admin, ""); !strings.Contains(w.Body.String(), `"visibility":"private"`) {
		t.Errorf("go private: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/workouts/"+id, "", friend, ""); w.Code != http.StatusNotFound {
		t.Errorf("private workout: %d %s", w.Code, w.Body)
	}

	if w := do(a, "DELETE", "/api/social/friends/"+them.ID, "", admin, ""); w.Code != http.StatusNoContent {
		t.Errorf("unfriend: %d %s", w.Code, w.Body)
	}
	if w := do(a, "DELETE", "/api/social/friends/"+them.ID, "", admin, ""); w.Code != http.StatusNotFound {
		t.Errorf("unfriend twice: %d %s", w.Code, w.Body)
	}
}
