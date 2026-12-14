package spots

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)

const board = `{"booking":true,"launched":true,"week":10,"month":30,"spots":[
{"state":"open","next":"2027-02-01T00:00:00Z"},
{"state":"booked","name":"Repo","line":"Finds files.","picture":"https://ai.ryoku.dev/web/api/spots/pictures/a.webp","link":"https://github.com/example/repo","start":"2027-01-25T00:00:00Z","end":"2027-02-01T00:00:00Z"},
{"state":"live","name":"Site","line":"Guides.","picture":"https://ai.ryoku.dev/web/api/spots/pictures/b.webp","link":"https://example.org","start":"2027-01-11T00:00:00Z","end":"2027-01-25T00:00:00Z"}]}`

func TestParse(t *testing.T) {
	b, err := Parse([]byte(board))
	if err != nil {
		t.Fatal(err)
	}
	at := b.At(now)
	if at[0].State != Open || at[1].State != Booked || at[2].State != Live || b.Week != 10 || b.Month != 30 || at[0].Next.Day() != 1 {
		t.Fatalf("%+v", b)
	}
}

// What cannot be trusted is refused whole or left out, never shown.
func TestParseRefuses(t *testing.T) {
	for name, in := range map[string]string{
		"two spots":          `{"booking":true,"week":10,"month":30,"spots":[{"state":"open"},{"state":"open"}]}`,
		"an unknown state":   strings.Replace(board, `"booked"`, `"paid"`, 1),
		"no price":           strings.Replace(board, `"week":10`, `"week":0`, 1),
		"a nameless booking": strings.Replace(board, `"name":"Repo"`, `"name":" "`, 1),
		"a page":             `<!doctype html>`,
		"too much":           board + strings.Repeat(" ", maxBoard),
	} {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestOnlySafeAddresses(t *testing.T) {
	for _, bad := range []string{"http://ai.ryoku.dev/web/api/spots/pictures/a.webp", "https://ai.ryoku.dev.example.org/a.webp", "https://ai.ryoku.dev@example.org/a.webp", "https://example.org/a.webp"} {
		b, err := Parse([]byte(strings.Replace(board, "https://ai.ryoku.dev/web/api/spots/pictures/a.webp", bad, 1)))
		if err != nil || b.Spots[1].Picture != "" {
			t.Errorf("picture %s: %v %v", bad, b.Spots[1].Picture, err)
		}
	}
	for _, bad := range []string{"http://example.org", "file:///etc/passwd", "javascript:alert(1)", "https://", "--help"} {
		b, err := Parse([]byte(strings.Replace(board, "https://example.org", bad, 1)))
		if err != nil || b.Spots[2].Link != "" {
			t.Errorf("link %s: %v %v", bad, b.Spots[2].Link, err)
		}
	}
}

func TestReservedSaysNothing(t *testing.T) {
	b, err := Parse([]byte(strings.Replace(board, `"booked"`, `"reserved"`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if s := b.Spots[1]; s.Name+s.Line+s.Picture+s.Link != "" {
		t.Fatalf("a reserved spot shows %+v", s)
	}
}

func TestEndedIsOpen(t *testing.T) {
	b, _ := Parse([]byte(board))
	if s := b.At(now.AddDate(0, 0, 6))[2]; s.State != Open || s.Name != "" {
		t.Fatalf("an ended spot is %+v", s)
	}
}

func TestShown(t *testing.T) {
	all := `{"booking":false,"week":10,"month":30,"spots":[{"state":"open"},{"state":"open"},{"state":"open"}]}`
	closed, err := Parse([]byte(all))
	if err != nil || closed.Shown(now) {
		t.Errorf("closed and empty: shown %v, %v", closed.Shown(now), err)
	}
	open, _ := Parse([]byte(strings.Replace(all, "false", "true", 1)))
	if !open.Shown(now) {
		t.Error("open for booking is hidden")
	}
	taken, _ := Parse([]byte(strings.Replace(board, `"booking":true`, `"booking":false`, 1)))
	if !taken.Shown(now) || (Board{}).Shown(now) {
		t.Error("a booked spot is hidden, or nothing at all is shown")
	}
}

func TestFetchKeepsTheLastGoodCopy(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	answer, asked := board, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if len(r.Cookies()) > 0 || r.URL.RawQuery != "" || strings.Contains(strings.ToLower(r.UserAgent()), "linux") {
			t.Error("the request says something about the person")
		}
		w.Write([]byte(answer))
	}))
	defer srv.Close()
	if len(Saved().Spots) != 0 {
		t.Fatal("a copy before the first answer")
	}
	if _, err := fetch(t.Context(), srv.URL); err != nil || asked != 1 {
		t.Fatal(err, asked)
	}
	answer = "<html>"
	if _, err := fetch(t.Context(), srv.URL); err == nil {
		t.Fatal("a page was read as spots")
	}
	if b := Saved(); len(b.Spots) != 3 || b.Spots[1].Name != "Repo" {
		t.Fatalf("the good copy is gone: %+v", b)
	}
}
