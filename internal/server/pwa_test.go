package server

import (
	"bytes"
	"encoding/json"
	"image/png"
	"mime"
	"net/http"
	"slices"
	"strings"
	"testing"

	kfui "github.com/dmikalova/keyforge-ui"
)

func TestPWAManifest(t *testing.T) {
	rec := get(t, "keyforge.cards", "/manifest.webmanifest")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	if ct, _, _ := mime.ParseMediaType(
		rec.Header().Get("Content-Type"),
	); ct != "application/manifest+json" {
		t.Errorf(
			"content type = %q, want application/manifest+json",
			rec.Header().Get("Content-Type"),
		)
	}

	var m struct {
		Shortcuts []struct {
			URL string `json:"url"`
		} `json:"shortcuts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("manifest is not JSON: %v", err)
	}

	var got []string
	for _, s := range m.Shortcuts {
		got = append(got, s.URL)
	}

	var want []string

	for _, a := range kfui.Apps {
		if a.ID != kfui.Landing {
			want = append(want, "/"+a.ID)
		}
	}

	slices.Sort(got)
	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Errorf("shortcuts = %v, want %v", got, want)
	}

	if !slices.Contains(got, "/codex") {
		t.Error("shortcuts have no /codex")
	}
}

func TestPWAIcon(t *testing.T) {
	rec := get(t, "keyforge.cards", "/pwa/icon-192.png")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	if _, err := png.Decode(bytes.NewReader(rec.Body.Bytes())); err != nil {
		t.Errorf("icon is not a PNG: %v", err)
	}
}

func TestLandingLinksManifest(t *testing.T) {
	body := get(t, "keyforge.cards", "/").Body.String()
	if !strings.Contains(
		body,
		`<link rel="manifest" href="/manifest.webmanifest" crossorigin="use-credentials">`,
	) {
		t.Error("landing page has no manifest link")
	}
}

// TestAmasserHostJoinsTheApp checks that amasser.keyforge.cards, which this
// server also serves, has the association file.
func TestAmasserHostJoinsTheApp(t *testing.T) {
	t.Parallel()

	for _, host := range []string{"keyforge.cards", "amasser.keyforge.cards"} {
		w := get(t, host, "/.well-known/web-app-origin-association")
		if w.Code != http.StatusOK ||
			!bytes.Contains(w.Body.Bytes(), []byte(`"https://keyforge.cards/"`)) {
			t.Errorf("%s: %d %s", host, w.Code, w.Body)
		}
	}
}

// TestAcceptCH checks that the pages ask for the color scheme of the browser,
// so the manifest request carries it.
func TestAcceptCH(t *testing.T) {
	t.Parallel()

	if got := get(t, "keyforge.cards", "/").Header().Get("Accept-CH"); got != kfui.PWAClientHint {
		t.Errorf("Accept-CH = %q", got)
	}
}
