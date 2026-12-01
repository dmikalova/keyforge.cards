package server

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge.cards/internal/web"
)

// hosts maps each host to the name of its link preview image.
var hosts = map[string]string{
	"keyforge.cards":         "img/keyforge-og.jpg",
	"amasser.keyforge.cards": "img/amasser-og.jpg",
}

func get(t *testing.T, host, target string) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.Host = host
	w := httptest.NewRecorder()
	New(nil).Handler().ServeHTTP(w, r)

	return w
}

func TestHealth(t *testing.T) {
	w := get(t, "localhost:8080", "/health")
	if w.Code != http.StatusOK || w.Body.String() != "OK" {
		t.Errorf("health: %d %q", w.Code, w.Body.String())
	}
}

func TestLandingPage(t *testing.T) {
	// The port in the Host header does not change the site.
	for _, host := range []string{"keyforge.cards", "localhost:8080"} {
		w := get(t, host, "/")
		page := w.Body.String()

		if w.Code != http.StatusOK ||
			!strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s: %d %s", host, w.Code, w.Header().Get("Content-Type"))
		}

		for _, want := range []string{
			"<title>keyforge.cards</title>",
			"Amasser",
			"Bingo",
			"Card Gallery",
			"https://amasser.keyforge.cards",
			"https://bingo.keyforge.cards",
			"https://gallery.keyforge.cards",
			"https://chains.keyforge.cards",
			"https://decks.keyforge.cards",
			"https://keyfordle.keyforge.cards",
			"https://learn.keyforge.cards",
			"&rarr;",
			"data-theme-picker",
			`src="` + web.Asset("js/theme.js") + `"`,
			`href="` + web.Asset("css/theme.css") + `"`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: the landing page has no %q", host, want)
			}
		}
	}
}

func TestAmasserPage(t *testing.T) {
	w := get(t, "amasser.keyforge.cards", "/")
	page := w.Body.String()

	for _, want := range []string{
		"<title>Amasser &middot; keyforge.cards</title>",
		"Master Vault",
		"Chrome Web Store",
		"Firefox Add-ons",
		"&mdash;",
		`href="https://keyforge.cards"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the Amasser page has no %q", want)
		}
	}

	// The Amasser page keeps its own colors: no theme files.
	if strings.Contains(page, "theme.js") || strings.Contains(page, "data-theme-picker") {
		t.Error("the Amasser page loads the themes")
	}
}

// Each host serves its own link preview image, and its page points at it.
func TestLinkPreviews(t *testing.T) {
	for host, img := range hosts {
		page := get(t, host, "/").Body.String()
		if !strings.Contains(page, `<meta property="og:image" content="https://`+host+`/og.jpg"`) ||
			!strings.Contains(page, `<meta property="og:url" content="https://`+host+`/"`) {
			t.Errorf("%s: the page does not point at its preview", host)
		}

		want, err := fs.ReadFile(web.Static, img)
		if err != nil {
			t.Fatal(err)
		}

		w := get(t, host, "/og.jpg")
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" ||
			!bytes.Equal(w.Body.Bytes(), want) {
			t.Errorf("%s/og.jpg: %d %s", host, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

// Every host serves the same theme files and favicon at the old URLs.
func TestSharedFiles(t *testing.T) {
	files := []struct{ target, name, ctype string }{
		{"/theme/theme.css", "css/theme.css", "text/css"},
		{"/theme/theme.js", "js/theme.js", "javascript"},
		{"/favicon.svg", "img/favicon.svg", "image/svg+xml"},
	}

	for host := range hosts {
		for _, f := range files {
			want, err := fs.ReadFile(web.Static, f.name)
			if err != nil {
				t.Fatal(err)
			}

			w := get(t, host, f.target)
			if w.Code != http.StatusOK ||
				!strings.Contains(w.Header().Get("Content-Type"), f.ctype) ||
				!bytes.Equal(w.Body.Bytes(), want) {
				t.Errorf("%s%s: %d %s", host, f.target, w.Code, w.Header().Get("Content-Type"))
			}
		}
	}
}

// The versioned static files get the long cache lifetime.
func TestStaticFiles(t *testing.T) {
	w := get(t, "keyforge.cards", web.Asset("css/keyforge.css"))
	if w.Code != http.StatusOK ||
		!strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("static: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}

	if w := get(t, "keyforge.cards", "/static/nope.css"); w.Code != http.StatusNotFound {
		t.Errorf("a missing static file: %d", w.Code)
	}

	if w := get(t, "keyforge.cards", "/nope"); w.Code != http.StatusNotFound {
		t.Errorf("a missing page: %d", w.Code)
	}
}

// The theme script lists every theme in the stylesheet, so it reads only a
// cookie that names a known theme.
func TestThemeScriptListsEveryTheme(t *testing.T) {
	css, err := fs.ReadFile(web.Static, "css/theme.css")
	if err != nil {
		t.Fatal(err)
	}

	js, err := fs.ReadFile(web.Static, "js/theme.js")
	if err != nil {
		t.Fatal(err)
	}

	names := regexp.MustCompile(`\[data-theme="([a-z0-9-]+)"\]`).FindAllSubmatch(css, -1)
	if len(names) < 2 {
		t.Fatalf("the stylesheet has %d themes", len(names))
	}

	for _, m := range names {
		if !bytes.Contains(js, []byte(`["`+string(m[1])+`",`)) {
			t.Errorf("the theme script has no %s", m[1])
		}
	}
}

// Every host serves the same crawler policy.
func TestRobots(t *testing.T) {
	for host := range hosts {
		w := get(t, host, "/robots.txt")
		body := w.Body.String()

		if w.Code != http.StatusOK ||
			!strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") ||
			!strings.Contains(body, "User-agent: GPTBot") ||
			!strings.Contains(body, "User-agent: ClaudeBot") ||
			!strings.Contains(body, "Content-Signal: search=yes") {
			t.Errorf("%s/robots.txt: %d %q", host, w.Code, body)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	w := get(t, "keyforge.cards", "/")
	if w.Header().Get("X-Content-Type-Options") != "nosniff" ||
		w.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("headers: %v", w.Header())
	}
}

// A client that sends requests without a pause gets 429 once its burst is
// spent. The health check is not limited.
func TestRateLimit(t *testing.T) {
	h := New(nil).Handler()

	limited := false

	for range 1000 {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Host = "keyforge.cards"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		if w.Code == http.StatusTooManyRequests {
			limited = true

			break
		}
	}

	if !limited {
		t.Error("1000 requests in a row got no 429")
	}

	r := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("health after the limit: %d", w.Code)
	}
}
