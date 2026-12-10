package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abjelosevic88/pocket-homelab-lookout/internal/config"
)

// fakeAI is a Pocket Core whose Pocket AI has no Anthropic API key for
// apps: background requests get 403 api_key_required, the others an answer.
type fakeAI struct {
	*httptest.Server
	mu    sync.Mutex
	calls []bool // background flag of each inference request
}

const setupURL = "https://ai.test/settings/app-defaults#api-key"

func newFakeAI(t *testing.T) *fakeAI {
	f := &fakeAI{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/links/status":
			io.WriteString(w, `[{"app":"ai","scope":"inference:write","on":true,"state":"on"}]`)
		case "/api/v1/links/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "pcx_ai", "url": f.URL})
		case "/api/v1/inference/models":
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []any{}, "api_key": false, "setup_url": setupURL})
		case "/api/v1/inference":
			var in struct{ Background bool }
			_ = json.NewDecoder(r.Body).Decode(&in)
			f.mu.Lock()
			f.calls = append(f.calls, in.Background)
			f.mu.Unlock()
			if in.Background {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "This runs by itself, so it needs an Anthropic API key.", "code": "api_key_required", "setup_url": setupURL})
				return
			}
			io.WriteString(w, `{"text":"{\"summary\":\"Price dropped to 35 €\",\"match\":false,\"reason\":\"35 € is not under 30 €\"}"}`)
		default:
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeAI) seen() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.calls...)
}

// A change the scheduler finds is judged as background work: without an
// API key Pocket AI refuses, the change is told without AI (it counts, as
// when no AI is connected) and a notice is kept. "Check now" by the person
// is judged as before.
func TestSchedulerJudgesWithAPIKeyOnly(t *testing.T) {
	f := newFakeAI(t)
	a := newApp(t, func(c *config.Config) { c.CoreURL, c.CoreRegistrationKey = f.URL, "key" })
	ctx := context.Background()
	uid := a.ids["Alice"]
	a.site.set("/p", htmlPage(`<h1>Kettle</h1><div id="price">Price: 49 €</div>`))
	w := a.ok(a.alice, "POST", "/api/v1/watches", map[string]any{"url": a.site.url("/p"), "fetch_mode": "fast", "ai_condition": "Only if under 30 €"})
	id := num(w, "id")
	a.check(a.alice, id) // the first look: nothing to judge

	// the scheduler's check
	a.site.set("/p", htmlPage(`<h1>Kettle</h1><div id="price">Price: 39 €</div>`))
	if _, err := a.st.DB.Exec(`UPDATE watches SET next_check_at = '2000-01-01T00:00:00Z' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	a.s.dispatch(ctx, make(chan struct{}, 2))
	var changes []any
	for i := 0; i < 100 && len(changes) == 0; i++ {
		time.Sleep(50 * time.Millisecond)
		if !a.s.isRunning(id) {
			changes = a.list(a.alice, "/api/v1/changes")
		}
	}
	if len(changes) != 1 {
		t.Fatalf("changes after the scheduler = %v", changes)
	}
	c := changes[0].(map[string]any)
	if c["matched"] != true || c["summary_by"] != "auto" || !strings.Contains(c["reason"].(string), "API key") {
		t.Fatalf("scheduler change = %v", c)
	}
	if got := f.seen(); len(got) != 1 || !got[0] {
		t.Fatalf("inference calls (background flags) = %v", got)
	}
	if n := a.s.aiKeyNotice(ctx, uid); n == nil || n.SetupURL != setupURL {
		t.Fatalf("notice = %+v", n)
	}
	status := a.ok(a.alice, "GET", "/api/v1/ai/status", nil)
	if status["api_key"] != false || status["setup_url"] != setupURL {
		t.Fatalf("ai status = %v", status)
	}

	// the person presses Check now: judged on their subscription as before
	a.site.set("/p", htmlPage(`<h1>Kettle</h1><div id="price">Price: 35 €</div>`))
	out := a.check(a.alice, id)
	if out["changed"] != true {
		t.Fatalf("check now = %v", out)
	}
	if got := f.seen(); len(got) != 2 || got[1] {
		t.Fatalf("inference calls after check now = %v", got)
	}
	ch := out["change"].(map[string]any)
	if ch["matched"] != false || ch["summary_by"] != "ai" {
		t.Fatalf("check now change = %v", ch)
	}

	// trying a condition is the person's too
	a.ok(a.alice, "POST", "/api/v1/ai/try", map[string]any{"change_id": num(ch, "id"), "condition": "Only if under 30 €"})
	if got := f.seen(); len(got) != 3 || got[2] {
		t.Fatalf("inference calls after try = %v", got)
	}
}
