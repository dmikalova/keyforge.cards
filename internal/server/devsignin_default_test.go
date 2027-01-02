package server

import (
	"net/http"
	"testing"
)

// A server without WithDevSignIn, which is every production build, has no
// /dev/sign-in, even on a loopback host.
func TestNoDevSignInByDefault(t *testing.T) {
	h := New(nil).Handler()

	for _, host := range []string{"localhost", "keyforge.cards", "amasser.keyforge.cards"} {
		w := serve(t, h, http.MethodGet, host, "/dev/sign-in?as=admin")
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: /dev/sign-in answered %d, want 404", host, w.Code)
		}

		if len(w.Result().Cookies()) != 0 {
			t.Errorf("%s: /dev/sign-in set a cookie", host)
		}
	}
}
