package installcounts

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"testing"
)

func TestFailureNeedsExactApprovalAndNeverEntersTheQueue(t *testing.T) {
	var preview string
	calls := 0
	isolated(t, func(req *http.Request) (*http.Response, error) {
		calls++
		body, err := io.ReadAll(req.Body)
		if err != nil || req.Method != "POST" || req.URL.String() != endpoint || string(body) != preview {
			t.Fatalf("sent something other than preview %q", body)
		}
		if calls == 2 {
			return response(503, ""), nil
		}
		return response(204, ""), nil
	})
	check := func(body string) {
		var fields map[string]string
		if json.Unmarshal([]byte(body), &fields) != nil || len(fields) != 2 ||
			fields["item"] != "failures/ryoni/segfault" || !eventPattern.MatchString(fields["event"]) || body == preview {
			t.Fatalf("unsafe or repeated preview %q", body)
		}
		preview = body
	}
	for _, on := range []bool{false, true} {
		set(t, on)
		if sent, err := ReviewFailure(t.Context(), "ryoni", "segfault", func(body string) bool { check(body); return false }); sent || err != nil || calls != 0 {
			t.Fatal("cancelled review sent or failed", err)
		}
	}
	Record("failures", "ryoni/segfault")
	if len(logItems(t)) != 0 {
		t.Fatal("install consent allowed a failure")
	}
	set(t, false)
	for i := 1; i <= 2; i++ {
		sent, err := ReviewFailure(t.Context(), "ryoni", "segfault", func(body string) bool { check(body); return true })
		if sent != (i == 1) || (err != nil) != (i == 2) || calls != i || Enabled() {
			t.Fatal("unexpected submission or retry", sent, err, calls)
		}
	}
	if _, err := os.Stat(LogPath()); !os.IsNotExist(err) {
		t.Fatal("review produced an install log")
	}
}

func TestUntrustedFailureDataNeverReachesReview(t *testing.T) {
	isolated(t, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network"); return nil, nil })
	approve := func(string) bool { t.Fatal("preview displayed"); return true }
	for _, pair := range [][2]string{{"/home/user/ryoni", "segfault"}, {"ryoni", "log text"}, {"ryoni/abort", "crash"}, {"ryoni", "crash\n"}, {"my-app", "crash"}} {
		if sent, err := ReviewFailure(t.Context(), pair[0], pair[1], approve); sent || err == nil {
			t.Fatal(pair)
		}
	}
	t.Setenv("RYOSTORE_APP_PREVIEW", "1")
	if sent, err := ReviewFailure(t.Context(), "ryoni", "crash", approve); sent || err == nil {
		t.Fatal("preview mode accepted a report")
	}
}
