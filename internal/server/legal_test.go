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
			"<code>kf_session</code>", "<code>kf-theme</code>", "<code>kf-lang</code>", "<code>tz</code>", "<code>mk_js</code>",
			"13 and older",
			`href="https://keyforge.cards/account"`,
			"does not keep them",
			`<a href="https://mklv.tech">mklv.tech</a>`,
			"<code>kf_refreshed</code>",
			"30 days",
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
			`<time datetime="2027-01-01">`,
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

// The credits page is on the apex host only, and it lists the three groups
// of credits.
func TestCreditsPage(t *testing.T) {
	w := get(t, "keyforge.cards", "/credits")
	page := w.Body.String()

	if w.Code != http.StatusOK {
		t.Fatalf("/credits: %d", w.Code)
	}

	for _, want := range []string{
		"<title>Credits · keyforge.cards</title>",
		"<h1>Credits</h1>",
		"<h2>Official</h2>", "<h2>Community</h2>", "<h2>Tech</h2>",
		"Ghost Galaxy", "Archon Arcana", "Decks of KeyForge", "The Archivist", "Datastar",
		`<a class="mk-about-link" href="https://keyforge.cards/credits">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("/credits has no %q", want)
		}
	}

	if w := get(t, "amasser.keyforge.cards", "/credits"); w.Code != http.StatusNotFound {
		t.Errorf("/credits on another host: %d, want 404", w.Code)
	}
}
