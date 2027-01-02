package server

import (
	"bytes"
	"context"
	"encoding/json"
	"html"
	"image"
	"image/color"
	"image/draw"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/theme"
	xwebp "golang.org/x/image/webp"

	"github.com/dmikalova/keyforge.cards/internal/tilecards"
	"github.com/dmikalova/keyforge.cards/internal/web"
)

// hosts maps each host to its app ID in keyforge-ui.
var hosts = map[string]string{
	"keyforge.cards":         kfui.Landing,
	"amasser.keyforge.cards": kfui.Amasser,
}

func get(t *testing.T, host, target string) *httptest.ResponseRecorder {
	t.Helper()

	return serve(t, New(nil).Handler(), http.MethodGet, host, target)
}

func serve(t *testing.T, h http.Handler, method, host, target string) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(method, target, nil)
	r.Host = host
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	return w
}

func TestHealth(t *testing.T) {
	w := get(t, "localhost:8080", "/health")
	if w.Code != http.StatusOK || w.Body.String() != "OK" {
		t.Errorf("health: %d %q", w.Code, w.Body.String())
	}
}

// The frame parts that both pages get from the shared shell: the sticky
// header with the mark and the brand, the menu, the dialogs and the theme
// files. No page has a footer.
var frameParts = []string{
	`id="mk-header"`,
	`class="mk-mark" href="https://keyforge.cards"`,
	`class="mk-brand"`,
	`id="mk-menu-button"`,
	`id="mk-about"`,
	`id="mk-theme"`,
	// The theme script, the theme CSS and base.css are in the page (mklv-ui
	// layout), so the first paint needs no more requests.
	"globalThis.mklvTheme",
	"--primary:",
	"min-height: 100vh",
	// The Ghost Galaxy disclaimer is in the About dialog.
	"Ghost Galaxy does not endorse this site.",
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

		want := append([]string{
			"<title>keyforge.cards: KeyForge tools, mini games and a rules guide</title>",
			`<span class="mk-name">KF Cards</span>`,
			`<h2 id="learn">Play KeyForge</h2>`,
			`<a class="app" href="https://learn.keyforge.cards/local" data-app="local">`,
			kfui.ArtURL("map/kf-map.webp"),
			`<h2 id="keyforge-tools">KeyForge Tools</h2>`,
			`<h2 id="keyforge-mini-games">KeyForge Mini Games</h2>`,
			`<span class="mk-sr">Gallery</span>`,
			`<span class="mk-sr">KeyFordle</span>`,
			"<span>Source code</span></a>",
			"https://github.com/dmikalova/keyforge.cards",
		}, frameParts...)

		if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%s: Cache-Control %q, want no-cache", host, cc)
		}

		// Chains and Bingo show the live tile of today from their own host,
		// Cards a random tile of the seed of the page, and Decks the deck
		// list image of the seed, without a mask.
		seed := pageSeed(t, page)

		for _, a := range kfui.Apps[1:] {
			// The Discord bot has no tile: More tools links to it.
			if !a.IsSite() {
				continue
			}

			if u, ok := a.RandomDecklist(seed); ok {
				want = append(
					want,
					`<img class="preview-art preview-deck" src="`+html.EscapeString(
						u,
					)+`" style="background-image:url(/static/kfui/previews/decklist-blank.webp?v=`,
					`" width="1200" height="860" alt=""`,
					`<span class="preview-title" aria-hidden="true">`+a.PreviewTitle()+`</span>`,
				)

				continue
			}

			img, mask := web.LandingSite.Files.Asset(
				a.TileFile(),
			), web.LandingSite.Files.Asset(
				a.TileMaskFile(),
			)
			if li, lm, ok := a.LiveTile(seed); ok {
				img, mask = li, lm
			}

			want = append(
				want,
				`href="`+a.URL()+`"`,
				a.Description,
				`<img class="preview-art" src="`+html.EscapeString(img)+`" style="`,
				`mask-image:url(`+html.EscapeString(mask)+`)`,
				`<span class="preview-title" aria-hidden="true">`+a.PreviewTitle()+`</span>`,
			)
		}

		for _, s := range want {
			if !strings.Contains(page, s) {
				t.Errorf("%s: the landing page has no %q", host, s)
			}
		}

		if strings.Contains(page, "<footer") {
			t.Errorf("%s: the landing page has a footer", host)
		}
	}
}

// The landing page groups the apps in the order of the registry.
func TestLandingGroups(t *testing.T) {
	page := get(t, "keyforge.cards", "/").Body.String()
	got := regexp.MustCompile(`data-app="([a-z-]+)"`).FindAllStringSubmatch(page, -1)

	var ids []string
	for _, m := range got {
		ids = append(ids, m[1])
	}

	want := "learn codex local decks gallery amasser keyfordle chains bingo"
	if strings.Join(ids, " ") != want {
		t.Errorf("apps = %v, want %s", ids, want)
	}
}

// The landing page has a WebSite JSON-LD with the sites as parts.
func TestLandingStructuredData(t *testing.T) {
	page := get(t, "keyforge.cards", "/").Body.String()
	m := regexp.MustCompile(`<script type="application/ld\+json">(.*?)</script>`).
		FindStringSubmatch(page)

	if m == nil {
		t.Fatal("the landing page has no JSON-LD")
	}

	var ld struct {
		Type    string `json:"@type"`
		URL     string `json:"url"`
		HasPart []struct {
			URL string `json:"url"`
		} `json:"hasPart"`
	}

	if err := json.Unmarshal([]byte(m[1]), &ld); err != nil {
		t.Fatal(err)
	}

	if ld.Type != "WebSite" || ld.URL != "https://keyforge.cards/" || len(ld.HasPart) != 8 {
		t.Errorf("JSON-LD = %+v", ld)
	}
}

// The title and the description are long enough for the search results.
func TestLandingMeta(t *testing.T) {
	page := get(t, "keyforge.cards", "/").Body.String()
	m := regexp.MustCompile(`<meta name="description" content="([^"]*)">`).
		FindStringSubmatch(page)

	if m == nil || len(m[1]) < 120 || len(m[1]) > 160 {
		t.Errorf("description %q is not 120 to 160 characters", m)
	}
}

func TestAmasserPage(t *testing.T) {
	w := get(t, "amasser.keyforge.cards", "/")
	page := w.Body.String()

	for _, want := range append([]string{
		"<title>Amasser · keyforge.cards</title>",
		`<span class="mk-name">Amasser</span>`,
		"Master Vault",
		"Chrome Web Store",
		"Firefox Add-ons",
		"&mdash;",
		`<a href="https://github.com/dmikalova/keyforge-amasser" class="button secondary">`,
		`<a class="mk-about-link" href="https://github.com/dmikalova/keyforge-amasser" rel="noopener">`,
	}, frameParts...) {
		if !strings.Contains(page, want) {
			t.Errorf("the Amasser page has no %q", want)
		}
	}

	if strings.Contains(page, "<footer") || strings.Contains(page, "ld+json") {
		t.Error("the Amasser page has a footer or the landing JSON-LD")
	}
}

// TestAccountPage checks the account page of keyforge.cards: its sections,
// its script, and no page on the Amasser host.
func TestAccountPage(t *testing.T) {
	w := get(t, "keyforge.cards", "/account")
	if w.Code != http.StatusOK {
		t.Fatalf("account: %d", w.Code)
	}

	page := w.Body.String()
	for _, want := range []string{
		"<title>Account · keyforge.cards</title>",
		`<meta name="robots" content="noindex`,
		"<h1>keyforge.cards Account</h1>",
		`data-login="https://login.keyforge.cards"`,
		`data-decks="https://decks.keyforge.cards"`,
		`data-mk-open="mk-theme"`,
		`data-mk-open="mk-lang"`,
		`id="account-share-all"`,
		`data-share="decks"`,
		`<label for="account-username-input">User name</label>`,
		`<label for="account-avatar-input">`,
		`id="account-identities"`,
		`id="account-tags"`,
		`<label for="account-field-input">New detail</label>`,
		`data-act="delete-account"`,
		`href="https://login.keyforge.cards/account/export"`,
		"js/account.js",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the account page has no %q", want)
		}
	}

	if w := get(t, "amasser.keyforge.cards", "/account"); w.Code != http.StatusNotFound {
		t.Errorf("amasser account: %d, want 404", w.Code)
	}
}

func TestAmasserSettingsPage(t *testing.T) {
	page := get(t, "amasser.keyforge.cards", "/").Body.String()
	if !strings.Contains(
		page,
		`<a href="/sync" class="button" id="amasser-settings-link" hidden>`,
	) ||
		!strings.Contains(page, "js/amasser.js") {
		t.Error("the Amasser page has no hidden sync link or no script")
	}

	w := get(t, "amasser.keyforge.cards", "/sync")
	page = w.Body.String()

	if w.Code != http.StatusOK {
		t.Fatalf("sync: %d", w.Code)
	}

	for _, want := range []string{
		"<title>Amasser sync · keyforge.cards</title>",
		`<meta name="robots" content="noindex`,
		`<link rel="canonical" href="https://amasser.keyforge.cards/sync">`,
		`<h1 class="mk-sr">Amasser</h1>`,
		`id="amasser-form" class="settings" hidden`,
		"Looking for the Amasser extension",
		`<details id="amasser-errors" class="sync-log">`,
		`<ul id="amasser-accounts" class="accounts"`,
		`<button type="button" id="amasser-reset" class="button danger">Clear all Amasser data</button>`,
		`<dialog id="amasser-reset-dialog" class="mk-dialog" aria-labelledby="amasser-reset-title">`,
		`name="notes.winner" value="dok"`,
		"js/amasser.js",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the sync page has no %q", want)
		}
	}

	// The sections come in the order of use: the sync, its errors and the
	// accounts first, the options after them.
	last := -1
	for _, id := range []string{
		"amasser-h-sync", "amasser-errors", "amasser-h-accounts",
		`name="targets.dok"`, "amasser-mapping-section", `name="remove.dok"`,
		`name="notes.sync"`, `name="links.dok"`, "amasser-h-data",
	} {
		i := strings.Index(page, id)
		if i < last {
			t.Errorf("%s is out of order", id)
		}

		last = i
	}

	if strings.Contains(page, "amasser-tab") || strings.Contains(page, "Full resync") {
		t.Error("the sync page has tabs")
	}

	w = get(t, "amasser.keyforge.cards", "/settings")
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/sync" {
		t.Errorf("settings: %d to %q", w.Code, w.Header().Get("Location"))
	}

	// The scan page has its own URL, also for the old refile link.
	w = get(t, "amasser.keyforge.cards", "/scan?refile=1")
	scan := w.Body.String()
	if w.Code != http.StatusOK ||
		!strings.Contains(
			scan,
			`<link rel="canonical" href="https://amasser.keyforge.cards/scan">`,
		) ||
		!strings.Contains(scan, `<meta name="robots" content="noindex`) ||
		!strings.Contains(scan, `id="scan-app"`) ||
		strings.Contains(scan, `id="amasser-form"`) {
		t.Errorf("scan page: %d", w.Code)
	}

	// Each part marks itself in the navigation.
	for path, want := range map[string]string{
		"/sync":   `<a href="/sync" aria-current="page">Sync</a>`,
		"/scan":   `<a href="/scan" aria-current="page">Scan</a>`,
		"/import": `<a href="/import" aria-current="page">Import</a>`,
	} {
		if !bytes.Contains(get(t, "amasser.keyforge.cards", path).Body.Bytes(), []byte(want)) {
			t.Errorf("%s does not mark its entry: %s", path, want)
		}
	}

	for _, path := range []string{"/settings", "/sync", "/scan", "/import"} {
		if w := get(t, "keyforge.cards", path); w.Code != http.StatusNotFound {
			t.Errorf("%s on the landing host: %d", path, w.Code)
		}
	}

	if bytes.Contains(
		get(t, "amasser.keyforge.cards", "/sitemap.xml").Body.Bytes(),
		[]byte("/sync"),
	) {
		t.Error("the sitemap lists the sync page")
	}

	// The import page is noindex, has its own canonical link, and is not in the sitemap.
	imp := get(t, "amasser.keyforge.cards", "/import")
	if imp.Code != http.StatusOK ||
		!bytes.Contains(
			imp.Body.Bytes(),
			[]byte(`<link rel="canonical" href="https://amasser.keyforge.cards/import">`),
		) ||
		!bytes.Contains(imp.Body.Bytes(), []byte(`<meta name="robots" content="noindex`)) ||
		!bytes.Contains(imp.Body.Bytes(), []byte(`id="import-app"`)) ||
		!bytes.Contains(imp.Body.Bytes(), []byte(`href="https://jtrussell.me/the-archivist/"`)) {
		t.Errorf("import page: %d", imp.Code)
	}

	if bytes.Contains(
		get(t, "amasser.keyforge.cards", "/sitemap.xml").Body.Bytes(),
		[]byte("/import"),
	) {
		t.Error("the sitemap lists the import page")
	}
}

// Each host serves its own link preview image from keyforge-ui, at the old
// /og.webp and at the versioned URL that its page points at.
func TestLinkPreviews(t *testing.T) {
	for host, id := range hosts {
		app, _ := kfui.AppByID(id)
		img := "previews/" + id + ".webp"
		versioned := "/static/" + app.PreviewFile() + "?v="

		page := get(t, host, "/").Body.String()
		if !strings.Contains(page, `<meta property="og:image" content="https://`+host+versioned) ||
			!strings.Contains(page, `<meta property="og:image:width" content="1200"`) ||
			!strings.Contains(page, `<meta property="og:url" content="https://`+host+`/"`) {
			t.Errorf("%s: the page does not point at its preview", host)
		}

		want, err := fs.ReadFile(kfui.Previews(), img)
		if err != nil {
			t.Fatal(err)
		}

		w := get(t, host, "/og.webp")
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/webp" ||
			!bytes.Equal(w.Body.Bytes(), want) {
			t.Errorf("%s/og.webp: %d %s", host, w.Code, w.Header().Get("Content-Type"))
		}

		if w := get(t, host, "/og.jpg"); w.Code != http.StatusMovedPermanently ||
			w.Header().Get("Location") != "/og.webp" {
			t.Errorf("%s/og.jpg: %d %s", host, w.Code, w.Header().Get("Location"))
		}

		if w := get(
			t,
			host,
			web.LandingSite.Files.Asset(app.PreviewFile()),
		); w.Code != http.StatusOK ||
			!bytes.Equal(w.Body.Bytes(), want) {
			t.Errorf("%s: the versioned preview: %d", host, w.Code)
		}
	}
}

// Every host serves the favicon at its old URL: the landing page and link
// previews point at it. The old theme files are gone: no site loads them.
func TestSharedFiles(t *testing.T) {
	bundle := web.LandingSite.Theme.FS()
	files := []struct{ target, name, ctype string }{
		{"/favicon.svg", strings.TrimPrefix(web.LandingSite.Theme.DefaultFavicon(), theme.Prefix),
			"image/svg+xml"},
	}

	for host := range hosts {
		for _, f := range files {
			want, err := fs.ReadFile(bundle, f.name)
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

	for _, old := range []string{"/theme/theme.css", "/theme/theme.js"} {
		if w := get(t, "keyforge.cards", old); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", old, w.Code)
		}
	}
}

// The versioned static files get the long cache lifetime.
func TestStaticFiles(t *testing.T) {
	w := get(t, "keyforge.cards", web.LandingSite.Files.Asset("css/keyforge.css"))
	if w.Code != http.StatusOK ||
		!strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("static: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}

	if w := get(t, "keyforge.cards", "/static/nope.css"); w.Code != http.StatusNotFound {
		t.Errorf("a missing static file: %d", w.Code)
	}
}

// A missing page gets the page of its site with the "Page not found"
// notice, the status 404 and a noindex, at the same URL.
func TestNotFound(t *testing.T) {
	for host, h1 := range map[string]string{
		"keyforge.cards":         "<h1>KeyForge tools, mini games and a rules guide</h1>",
		"amasser.keyforge.cards": "<h1>Amasser</h1>",
	} {
		w := get(t, host, "/nope")
		page := w.Body.String()

		if w.Code != http.StatusNotFound ||
			!strings.Contains(page, `id="mk-header"`) ||
			!strings.Contains(page, `<p class="mk-not-found-note">Page not found</p>`) ||
			!strings.Contains(page, `<meta name="robots" content="noindex">`) ||
			!strings.Contains(page, h1) ||
			strings.Contains(page, `rel="canonical"`) {
			t.Errorf("%s/nope: %d", host, w.Code)
		}
	}
}

// The feedback post is 503 when the form is off, and the pages have no
// feedback form. With a webhook, the pages have the form.
func TestFeedback(t *testing.T) {
	h := New(nil).Handler()

	if w := serve(t, h, http.MethodPost, "keyforge.cards", "/api/feedback"); w.Code !=
		http.StatusServiceUnavailable {
		t.Errorf("feedback off: %d", w.Code)
	}

	if bytes.Contains(get(t, "keyforge.cards", "/").Body.Bytes(), []byte(`id="mk-feedback"`)) {
		t.Error("the page has the feedback form with the form off")
	}

	on := New(
		nil,
	).WithFeedback(Feedback("https://discord.com/api/webhooks/1/x", nil, nil)).
		Handler()
	for host := range hosts {
		page := serve(t, on, http.MethodGet, host, "/").Body.String()
		if !strings.Contains(page, `id="mk-feedback"`) {
			t.Errorf("%s: the page has no feedback form with the form on", host)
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

// A path with a trailing slash goes to the path without it, and an HTTPS
// request gets the HSTS header.
func TestTrimSlashAndHSTS(t *testing.T) {
	w := get(t, "keyforge.cards", "/sitemap.xml/")
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/sitemap.xml" {
		t.Errorf("trailing slash: %d %q", w.Code, w.Header().Get("Location"))
	}

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "keyforge.cards"
	r.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	New(nil).Handler().ServeHTTP(rec, r)

	if !strings.HasPrefix(rec.Header().Get("Strict-Transport-Security"), "max-age=") ||
		rec.Header().Get("X-Robots-Tag") == "" {
		t.Errorf("headers: %v", rec.Header())
	}
}

// seedRef finds the seed of the random deck list of Decks in a page.
var seedRef = regexp.MustCompile(`https://decks\.keyforge\.cards/random/decklist\.webp\?s=(\d+)`)

// pageSeed returns the seed of the random tiles of a landing page.
func pageSeed(t *testing.T, page string) int {
	t.Helper()

	m := seedRef.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the landing page has no random deck list of Decks")
	}

	seed, ok := kfui.ParseTileSeed(m[1])
	if !ok {
		t.Fatalf("seed %q", m[1])
	}

	return seed
}

// TestRandomTileSeeds checks that the renders of the landing page give the
// random tiles new seeds, so a reload shows other decks and cards.
func TestRandomTileSeeds(t *testing.T) {
	seeds := map[int]bool{}

	for range 20 {
		seeds[pageSeed(t, get(t, "keyforge.cards", "/").Body.String())] = true
	}

	if len(seeds) < 2 {
		t.Errorf("20 renders have %d seeds", len(seeds))
	}
}

// TestLandingCardFan checks the Cards tile with a card pool: a fan of card
// images from the bucket, the same images for the same seed, and no tile
// picture. The Decks tile stays a deck list image.
func TestLandingCardFan(t *testing.T) {
	images := make([]string, 50)
	for i := range images {
		images[i] = "https://storage.googleapis.com/bucket/images/cards/set/" + strconv.Itoa(
			i,
		) + ".webp"
	}

	gallery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(kfui.TileCards{Images: images})
	}))
	t.Cleanup(gallery.Close)

	pool := tilecards.New(gallery.URL, nil, nil)
	if err := pool.Fetch(t.Context()); err != nil {
		t.Fatal(err)
	}

	h := New(nil).WithTileCards(pool).Handler()
	page := serve(t, h, http.MethodGet, "keyforge.cards", "/").Body.String()

	_, cards, ok := strings.Cut(page, `data-app="gallery"`)
	if !ok {
		t.Fatal("the landing page has no Cards tile")
	}

	cards, _, _ = strings.Cut(cards, "</a>")

	var want strings.Builder
	for _, u := range pool.Pick(pageSeed(t, page)) {
		want.WriteString(
			`<img class="fan-card" src="` + u + `" width="300" height="420" alt="">`,
		)
	}

	if !strings.Contains(
		cards,
		`<span class="preview preview-fan"><span class="fan">`+want.String()+`</span>`,
	) {
		t.Errorf("the Cards tile has no fan of the pool images: %s", cards)
	}

	if strings.Contains(cards, "preview-art") {
		t.Error("the Cards tile with a pool has a tile picture")
	}

	if !strings.Contains(
		page,
		`<img class="preview-art preview-deck" src="https://decks.keyforge.cards/random/decklist.webp?s=`,
	) {
		t.Error("the Decks tile has no deck list image")
	}
}

// TestCommunityIcons checks that each community link has the icon of its
// site from the public bucket, with an empty alt: the name is the text of
// the link.
func TestCommunityIcons(t *testing.T) {
	page := get(t, "keyforge.cards", "/").Body.String()

	for _, n := range []string{
		"keyforging", "archonarcana", "thecrucible", "decksofkeyforge", "drazscore", "reddit",
		"sloppylabwork", "keychain", "netherforgelions", "kfstats", "primordialdawn", "gamefound",
	} {
		img := `<img class="site-icon" src="` + kfui.Icon(
			"site/"+n+".webp",
		) + `" width="48" height="48" alt=""`
		if !strings.Contains(page, img) {
			t.Errorf("the landing page has no icon %q", n)
		}
	}
}

// TestCommunityOneList checks that every community site is in the one open
// list: the page has no closed list of more sites.
func TestCommunityOneList(t *testing.T) {
	page := get(t, "keyforge.cards", "/").Body.String()

	if strings.Contains(page, "<details") {
		t.Error("the landing page has a closed list")
	}

	if n := strings.Count(page, `<ul class="community">`); n != 1 {
		t.Errorf("the landing page has %d community lists, want 1", n)
	}

	for _, u := range []string{
		"https://sloppylabwork.com/",
		"https://keychain.sloppylabwork.com/",
		"https://netherforgelions.nl/",
		"https://kfstats.com/",
		"https://keyforging.com/welcome-to-primordial-dawn/",
		"https://gamefound.com/en/projects/ghost-galaxy-games/keyforge-shattered-reality",
		"https://gamefound.com/en/projects/yellow-king/keyforge-online",
	} {
		if !strings.Contains(page, `<a class="community-link" href="`+u+`">`) {
			t.Errorf("the landing page has no link to %s", u)
		}
	}
}

// TestMoreToolsSection checks that the last section is for everyone, that it
// links to the Discord bot from its keyforge-ui app with the Discord icon, and
// that only the Admin link starts hidden for the admin role.
func TestMoreToolsSection(t *testing.T) {
	page := get(t, "keyforge.cards", "/").Body.String()

	const open = `<section class="group group-more-tools" aria-labelledby="more-tools">`

	start := strings.Index(page, open)
	if start < 0 {
		t.Fatal("the More tools section is missing, or it is hidden")
	}

	if !strings.Contains(page, `<h2 id="more-tools">More tools</h2>`) {
		t.Error("the section has no More tools heading")
	}

	section, _, _ := strings.Cut(page[start:], "</section>")

	bot, _ := kfui.AppByID("discord-bot")

	for _, want := range []string{
		`<a class="community-link" href="` + bot.URL() + `">`,
		`<span class="app-name">` + bot.Name + `</span>`,
		`<span class="app-desc">` + bot.Description + `</span>`,
		`src="/static/img/discord.svg?v=`,
		`<li data-mk-role="admin" hidden>`,
		`href="https://admin.keyforge.cards"`,
		`href="https://keyforge.cards/privacy"`,
		`href="https://keyforge.cards/terms"`,
		`href="https://keyforge.cards/credits"`,
		`href="https://github.com/dmikalova/keyforge.cards"`,
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the More tools section has no %q", want)
		}
	}

	if strings.Count(section, "data-mk-role") != 1 || strings.Count(section, "<li") != 6 {
		t.Error("only the Admin link of the More tools section should have a role")
	}

	// The bot is not a tile, and Codex is an app of the Learn group.
	if strings.Contains(page, `data-app="discord-bot"`) ||
		strings.Contains(section, "codex.keyforge.cards") {
		t.Error("the bot has a tile, or the section links to Codex")
	}
}

// TestLandingRandomOG checks the link preview of the landing page with a
// card pool: a random preview of cards of the pool, a WebP at the preview
// size. Without the cards it sends the static preview.
func TestLandingRandomOG(t *testing.T) {
	images := make([]string, 50)
	for i := range images {
		images[i] = "https://storage.googleapis.com/bucket/images/cards/set/" + strconv.Itoa(
			i,
		) + ".webp"
	}

	gallery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(kfui.TileCards{Images: images})
	}))
	t.Cleanup(gallery.Close)

	pool := tilecards.New(gallery.URL, nil, nil)
	if err := pool.Fetch(t.Context()); err != nil {
		t.Fatal(err)
	}

	s := New(nil).WithTileCards(pool)
	s.randomOG.get = func(context.Context, string) (image.Image, error) {
		img := image.NewRGBA(image.Rect(0, 0, 300, 420))
		draw.Draw(
			img,
			img.Bounds(),
			image.NewUniform(color.RGBA{R: 200, A: 255}),
			image.Point{},
			draw.Src,
		)

		return img, nil
	}

	h := s.Handler()
	page := serve(t, h, http.MethodGet, "keyforge.cards", "/").Body.String()

	prefix := `<meta property="og:image" content="https://keyforge.cards` + RandomOGPath + "?s="

	_, rest, ok := strings.Cut(page, prefix)
	if !ok {
		t.Fatal("the landing page has no random preview")
	}

	seed, _, _ := strings.Cut(rest, `"`)

	w := serve(t, h, http.MethodGet, "keyforge.cards", RandomOGPath+"?s="+seed)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("random preview: %d %s", w.Code, w.Header().Get("Content-Type"))
	}

	cfg, err := xwebp.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
	if err != nil || cfg.Width != kfui.PreviewWidth || cfg.Height != kfui.PreviewHeight {
		t.Errorf("random preview: %dx%d %v", cfg.Width, cfg.Height, err)
	}

	if w := serve(
		t,
		h,
		http.MethodGet,
		"keyforge.cards",
		RandomOGPath+"?s=x",
	); w.Code != http.StatusNotFound {
		t.Errorf("bad seed: %d", w.Code)
	}

	if w := serve(
		t,
		h,
		http.MethodGet,
		"amasser.keyforge.cards",
		RandomOGPath+"?s=1",
	); w.Code != http.StatusNotFound {
		t.Errorf("amasser host: %d", w.Code)
	}

	empty := New(nil).WithTileCards(nil).Handler()
	if w := serve(
		t,
		empty,
		http.MethodGet,
		"keyforge.cards",
		RandomOGPath+"?s=1",
	); w.Code != http.StatusFound {
		t.Errorf("no pool: %d", w.Code)
	}
}

// TestAppRedirects checks that a site name on the landing host goes to the
// home page of the site.
func TestAppRedirects(t *testing.T) {
	for path, want := range map[string]string{
		"/learn":     "https://learn.keyforge.cards/",
		"/decks":     "https://decks.keyforge.cards/",
		"/gallery":   "https://gallery.keyforge.cards/",
		"/keyfordle": "https://keyfordle.keyforge.cards/",
	} {
		w := get(t, "keyforge.cards", path)
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != want {
			t.Errorf("%s: %d %q, want 301 %q", path, w.Code, w.Header().Get("Location"), want)
		}
	}
}

func TestWWWRedirect(t *testing.T) {
	for path, want := range map[string]string{
		"/":             "https://keyforge.cards/",
		"/privacy":      "https://keyforge.cards/privacy",
		"/learn?x=1":    "https://keyforge.cards/learn?x=1",
		"/static/x.css": "https://keyforge.cards/static/x.css",
	} {
		w := get(t, "www.keyforge.cards", path)
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != want {
			t.Errorf("%s: %d %q, want 301 %q", path, w.Code, w.Header().Get("Location"), want)
		}
	}
}
