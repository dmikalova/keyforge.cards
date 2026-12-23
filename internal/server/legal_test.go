package server

import (
	"net/http"
	"strings"
	"testing"
)

// The apex host serves the privacy policy and the terms of use in the page
// frame, with a canonical link on keyforge.cards and the date of the last
// change.
func TestLegalPages(t *testing.T) {
	for path, want := range map[string][]string{
		"/privacy": {
			"<title>Privacy · keyforge.cards</title>",
			"<h1>Privacy</h1>",
			"<code>kf_session</code>", "<code>kf-theme</code>", "<code>kf-lang</code>", "<code>tz</code>",
			"13 and older",
			`href="https://keyforge.cards/account"`,
			"does not keep them",
			"30 days",
			"<h3>App data and extension tokens</h3>",
			"64 KiB",
		},
		"/terms": {
			"<title>Terms of use · keyforge.cards</title>",
			"<h1>Terms of use</h1>",
			"Ghost Galaxy or Fantasy Flight Games",
			"13 and older",
			"robots.txt",
			`"as is"`,
			"Feedback item in the menu",
		},
	} {
		w := get(t, "keyforge.cards", path)
		page := w.Body.String()

		if w.Code != http.StatusOK ||
			!strings.Contains(w.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s: %d %s", path, w.Code, w.Header().Get("Content-Type"))
		}

		want = append(want,
			`id="mk-header"`,
			`<link rel="canonical" href="https://keyforge.cards`+path+`">`,
			`<time datetime="2026-12-23">`,
			`<a href="/privacy">Privacy</a>`,
			`<a href="/terms">Terms of use</a>`,
		)
		for _, s := range want {
			if !strings.Contains(page, s) {
				t.Errorf("%s has no %s", path, s)
			}
		}

		if !strings.Contains(
			page,
			`<a href="mailto:support@keyforge.cards">support@keyforge.cards</a>`,
		) {
			t.Errorf("%s has no support email address", path)
		}
	}
}

// The legal pages are on the apex host only. The Amasser host gets its 404
// page.
func TestLegalPagesApexOnly(t *testing.T) {
	for _, path := range []string{"/privacy", "/terms"} {
		if w := get(t, "amasser.keyforge.cards", path); w.Code != http.StatusNotFound {
			t.Errorf("amasser.keyforge.cards%s: %d", path, w.Code)
		}
	}
}

// The About dialog of each site links to the legal pages.
func TestAboutLinksLegal(t *testing.T) {
	for host := range hosts {
		page := get(t, host, "/").Body.String()
		for _, s := range []string{
			`<a class="mk-about-link" href="https://keyforge.cards/privacy">`,
			`<a class="mk-about-link" href="https://keyforge.cards/terms">`,
		} {
			if !strings.Contains(page, s) {
				t.Errorf("%s: the About dialog has no %s", host, s)
			}
		}
	}
}
