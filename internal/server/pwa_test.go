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
	if !strings.Contains(body, `<link rel="manifest" href="/manifest.webmanifest">`) {
		t.Error("landing page has no manifest link")
	}
}
