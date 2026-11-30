package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestPagesAreCompressed checks that both pages are sent with brotli.
func TestPagesAreCompressed(t *testing.T) {
	for host := range hosts {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Host = host
		r.Header.Set("Accept-Encoding", "gzip, deflate, br")

		w := httptest.NewRecorder()
		New(nil).Handler().ServeHTTP(w, r)

		if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "br" {
			t.Errorf("%s: got %d %v", host, w.Code, w.Header())
		}
	}
}
