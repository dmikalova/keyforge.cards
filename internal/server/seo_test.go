package server

import (
	"bytes"
	"encoding/xml"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// canonicalHosts maps each request host to the production host of its site.
// A Cloud Run host and a local host get the landing site.
var canonicalHosts = map[string]string{
	"keyforge.cards":                     "keyforge.cards",
	"amasser.keyforge.cards":             "amasser.keyforge.cards",
	"keyforge-cards-abc123-uc.a.run.app": "keyforge.cards",
	"localhost:8080":                     "keyforge.cards",
	"amasser.keyforge.cards:8080":        "amasser.keyforge.cards",
}

// Each page has a canonical link on its production host. The link drops the
// query, and og:url has the same value.
func TestCanonical(t *testing.T) {
	for host, prod := range canonicalHosts {
		for _, target := range []string{"/", "/?utm_source=x", "/?fbclid=1&theme=dis"} {
			page := get(t, host, target).Body.String()
			want := "https://" + prod + "/"

			if !strings.Contains(page, `<link rel="canonical" href="`+want+`">`) {
				t.Errorf("%s%s: the canonical is not %s", host, target, want)
			}

			if !strings.Contains(page, `<meta property="og:url" content="`+want+`">`) {
				t.Errorf("%s%s: og:url is not %s", host, target, want)
			}

			if strings.Count(page, `rel="canonical"`) != 1 {
				t.Errorf("%s%s: the page has more than one canonical", host, target)
			}
		}
	}
}

// A 404 page has no canonical link.
func TestCanonicalNotFound(t *testing.T) {
	w := get(t, "keyforge.cards", "/nope")
	if w.Code != http.StatusNotFound || bytes.Contains(w.Body.Bytes(), []byte("canonical")) {
		t.Errorf("404: %d %q", w.Code, w.Body.String())
	}
}

// Each host serves its own sitemap with its public pages.
func TestSitemap(t *testing.T) {
	for host, prod := range canonicalHosts {
		w := get(t, host, "/sitemap.xml")
		if w.Code != http.StatusOK ||
			!strings.HasPrefix(w.Header().Get("Content-Type"), "application/xml") {
			t.Fatalf("%s/sitemap.xml: %d %s", host, w.Code, w.Header().Get("Content-Type"))
		}

		var set struct {
			XMLName xml.Name `xml:"urlset"`
			URLs    []struct {
				Loc     string `xml:"loc"`
				LastMod string `xml:"lastmod"`
			} `xml:"url"`
		}

		if err := xml.Unmarshal(w.Body.Bytes(), &set); err != nil {
			t.Fatalf("%s/sitemap.xml: %v", host, err)
		}

		var locs []string

		for _, u := range set.URLs {
			locs = append(locs, u.Loc)

			if u.LastMod != "" {
				t.Errorf("%s/sitemap.xml: a lastmod %q with no real date", host, u.LastMod)
			}
		}

		want := []string{"https://" + prod + "/"}
		if prod == "keyforge.cards" {
			want = append(want, "https://keyforge.cards/discord-bot")
			want = append(want, "https://keyforge.cards/credits")
		}

		if !slices.Equal(locs, want) {
			t.Errorf("%s/sitemap.xml: %v, want %v", host, locs, want)
		}
	}

	if w := get(t, "keyforge.cards", "/sitemaps/1.xml"); w.Code != http.StatusNotFound {
		t.Errorf("a sitemap part of a one-part sitemap: %d", w.Code)
	}
}

// Each host's robots.txt points at its own sitemap.
func TestRobotsSitemap(t *testing.T) {
	for host, prod := range canonicalHosts {
		body := get(t, host, "/robots.txt").Body.String()

		want := "Sitemap: https://" + prod + "/sitemap.xml"
		if !slices.Contains(strings.Split(body, "\n"), want) {
			t.Errorf("%s/robots.txt has no %q:\n%s", host, want, body)
		}

		if strings.Count(body, "Sitemap:") != 1 {
			t.Errorf("%s/robots.txt has more than one Sitemap line:\n%s", host, body)
		}
	}
}
