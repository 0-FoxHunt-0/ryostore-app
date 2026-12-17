package team

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func answer(t *testing.T, status int, body string) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func TestNamesAreComparedAsGitHubDoes(t *testing.T) {
	if l := Bundled(); !l.Has("NEUR0MAP") || l.Has("") || l.Has("someone") {
		t.Errorf("the bundled team is %v", l)
	}
}

// Someone who left the organisation loses the badge, so GitHub's answer takes
// the place of the bundled names.
func TestTheAnswerReplacesTheBundledTeam(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if l, fresh := Saved(); fresh || !l.Has("neur0map") {
		t.Fatalf("without a saved answer the team is %v (%v)", l, fresh)
	}
	got, err := fetch(context.Background(), answer(t, 200, `[{"login":"Newcomer","id":1}]`))
	if err != nil || !got.Has("newcomer") || got.Has("neur0map") {
		t.Fatalf("got %v, %v", got, err)
	}
	if l, fresh := Saved(); !fresh || !l.Has("newcomer") {
		t.Errorf("the saved team is %v (%v)", l, fresh)
	}
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(path(), old, old); err != nil {
		t.Fatal(err)
	}
	if l, fresh := Saved(); fresh || !l.Has("newcomer") {
		t.Errorf("after a day the team is %v (%v)", l, fresh)
	}
}

func TestABadAnswerIsNotKept(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, tc := range []struct {
		status int
		body   string
	}{{403, `{"message":"rate limited"}`}, {200, `[]`}, {200, `[{"login":"not a name"}]`}, {200, `nonsense`}} {
		if _, err := fetch(context.Background(), answer(t, tc.status, tc.body)); err == nil {
			t.Errorf("%d %s was accepted", tc.status, tc.body)
		}
	}
	if l, _ := Saved(); !l.Has("neur0map") {
		t.Errorf("a bad answer was kept: %v", l)
	}
}
