package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dmikalova/mklv-ui/feedback"
)

type fakeSender struct {
	mu  sync.Mutex
	got []feedback.Message
}

func (f *fakeSender) Enabled() bool { return true }

func (f *fakeSender) Send(_ context.Context, m feedback.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.got = append(f.got, m)

	return nil
}

const goodReport = `{"version":"2.4.0","browser":"chrome","errors":[` +
	`{"site":"tco","account":"account 1","step":"import","kind":"import",` +
	`"deck":"42f7a620-5ce3-404e-bb45-41fae9de78a1"},` +
	`{"site":"mv","kind":"http","status":500,"route":"www.keyforgegame.com/api/users/v2/:id/decks/"}]}`

func postReport(t *testing.T, h http.Handler, body string) int {
	t.Helper()

	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/api/report",
		strings.NewReader(body),
	)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec.Code
}

func TestReportPostsOnceAWindow(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{}
	r := NewReports(sender, slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return now }

	if code := postReport(t, r, goodReport); code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", code)
	}

	if len(sender.got) != 1 {
		t.Fatalf("posts %d, want 1", len(sender.got))
	}

	body := sender.got[0].Body
	for _, want := range []string{"2.4.0 · chrome", "TCO · account 1 · import · import · decks 42f7a620", "MV · http · HTTP 500"} {
		if !strings.Contains(body, want) {
			t.Errorf("body %q does not hold %q", body, want)
		}
	}

	postReport(t, r, goodReport)

	if len(sender.got) != 1 {
		t.Fatalf("a repeat in the window posted: %d posts", len(sender.got))
	}

	now = now.Add(reportWindow)
	r.flush(t.Context())

	if len(sender.got) != 2 || !strings.Contains(sender.got[1].Body, "×1") {
		t.Fatalf("flush did not post the count: %+v", sender.got)
	}
}

func TestReportRefusesOtherFields(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{}
	r := NewReports(sender, slog.New(slog.NewTextHandler(io.Discard, nil)))

	bad := []string{
		`{"version":"2.4.0","browser":"chrome","errors":[{"site":"mv","text":"amy's deck"}]}`,
		`{"version":"2.4.0","browser":"chrome","errors":[{"account":"amy"}]}`,
		`{"version":"2.4.0","browser":"chrome","errors":[{"deck":"not a deck"}]}`,
		`{"version":"2.4.0","browser":"chrome","errors":[{"route":"x.com/a?token=1"}]}`,
		`{"version":"2.4.0","browser":"edge","errors":[{"site":"mv"}]}`,
		`{"version":"2.4.0","browser":"chrome","errors":[]}`,
		`{"version":"2.4.0","browser":"chrome","errors":[{"site":"mv"}]} {}`,
		strings.Repeat("x", reportMaxBytes+1),
	}
	for _, b := range bad {
		if code := postReport(t, r, b); code != http.StatusBadRequest {
			t.Errorf("status %d for %.60q, want 400", code, b)
		}
	}

	if len(sender.got) != 0 {
		t.Fatalf("a refused report posted: %+v", sender.got)
	}
}

func TestReportShowsTriesAndTime(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{}
	r := NewReports(sender, slog.New(slog.NewTextHandler(io.Discard, nil)))

	body := `{"version":"2.4.0","browser":"chrome","errors":[{"site":"kfc","step":"settings",` +
		`"kind":"http","status":503,"route":"decks.keyforge.cards/api/amasser/settings",` +
		`"ms":5018,"tries":3}]}`
	if code := postReport(t, r, body); code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", code)
	}

	if got := sender.got[0].Body; !strings.Contains(
		got,
		"HTTP 503 · `decks.keyforge.cards/api/amasser/settings` · 3 tries · 5.0 s",
	) {
		t.Errorf("body %q lacks the tries and the time", got)
	}

	for _, bad := range []string{`"ms":-1`, `"ms":600001`, `"tries":0`, `"tries":100`} {
		b := `{"version":"2.4.0","browser":"chrome","errors":[{"site":"mv",` + bad + `}]}`
		if code := postReport(t, r, b); code != http.StatusBadRequest {
			t.Errorf("status %d for %s, want 400", code, bad)
		}
	}
}
