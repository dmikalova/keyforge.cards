//go:build devsignin

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dmikalova/login/client"
	"github.com/dmikalova/login/client/clienttest"
)

// Run with: go test -tags devsignin ./internal/server
func TestDevSignIn(t *testing.T) {
	s, err := clienttest.New(clienttest.Config{})
	if err != nil {
		t.Fatal(err)
	}

	h := New(nil).
		WithFeedback(Feedback("https://discord.com/api/webhooks/1/x", nil, s.Client())).
		WithDevSignIn(s.Handler()).
		Handler()

	for _, c := range []struct {
		as    string
		id    string
		admin bool
		roles bool
	}{
		{"", clienttest.DevUserID, false, false},
		{"user", clienttest.DevUserID, false, false},
		{"other", clienttest.DevOtherID, false, false},
		{"admin", clienttest.DevAdminID, true, false},
		{"roles", clienttest.DevRolesID, false, true},
	} {
		w := serveLocal(t, h, http.MethodGet, "localhost", "/dev/sign-in?as="+c.as+"&next=/account")
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/account" {
			t.Errorf("as=%q: %d to %q", c.as, w.Code, w.Header().Get("Location"))
		}

		r := httptest.NewRequest(http.MethodGet, "/account", nil)
		for _, ck := range w.Result().Cookies() {
			r.AddCookie(ck)
		}

		u, state := s.Client().Authenticate(r)
		if state != client.SignedIn || u == nil || u.ID != c.id || u.Admin != c.admin ||
			(len(u.Roles) > 0) != c.roles {
			t.Errorf("as=%q: user %+v, state %v", c.as, u, state)
		}

		// The feedback form knows the reader too.
		if p, ok := identify(s.Client())(r); !ok || p.ID != c.id {
			t.Errorf("as=%q: feedback reader %+v, %v", c.as, p, ok)
		}
	}

	w := serveLocal(t, h, http.MethodGet, "localhost", "/dev/sign-in?next=//evil.example")
	if w.Header().Get("Location") != "/" {
		t.Errorf("next: %q", w.Header().Get("Location"))
	}

	if w := serveLocal(
		t,
		h,
		http.MethodGet,
		"keyforge.cards",
		"/dev/sign-in",
	); w.Code != http.StatusNotFound {
		t.Errorf("a public host: %d", w.Code)
	}

	// A loopback Host from a remote address is no sign-in.
	if w := serve(
		t,
		h,
		http.MethodGet,
		"localhost",
		"/dev/sign-in",
	); w.Code != http.StatusNotFound {
		t.Errorf("a remote address: %d", w.Code)
	}

	if w := serveLocal(
		t,
		h,
		http.MethodPost,
		"localhost",
		"/dev/sign-in",
	); w.Code == http.StatusSeeOther {
		t.Error("POST signed in")
	}

	// A token of another key is no reader.
	other, _ := clienttest.New(clienttest.Config{})
	w = serveLocal(t, h, http.MethodGet, "localhost", "/dev/sign-in")
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	for _, ck := range w.Result().Cookies() {
		r.AddCookie(ck)
	}

	if u, _ := other.Client().Authenticate(r); u != nil {
		t.Error("another signer accepts the token")
	}

}

// serveLocal is serve from a loopback address, as the handler of
// /dev/sign-in requires.
func serveLocal(
	t *testing.T, h http.Handler, method, host, target string,
) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(method, target, nil)
	r.Host = host
	r.RemoteAddr = "127.0.0.1:50000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	return w
}
