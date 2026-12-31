package server

import (
	"net/http"
	"strings"
	"testing"
)

// The apex host serves the Discord bot page in the page frame, with its
// title, description, canonical link, OG tags and the invite button.
func TestDiscordBotPage(t *testing.T) {
	w := get(t, "keyforge.cards", "/discord-bot")
	page := w.Body.String()

	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("%d %s", w.Code, w.Header().Get("Content-Type"))
	}

	for _, s := range []string{
		`<title>Discord Bot · keyforge.cards</title>`,
		`<meta name="description" content="The KeyForge Discord bot`,
		`<link rel="canonical" href="https://keyforge.cards/discord-bot">`,
		`<meta property="og:url" content="https://keyforge.cards/discord-bot">`,
		`<meta property="og:title" content="Discord Bot · keyforge.cards">`,
		`<meta property="og:image" content="https://keyforge.cards/static/kfui/previews/discord-bot.webp?v=`,
		`id="mk-header"`,
		`<h1>Discord Bot</h1>`,
		`href="https://bots.keyforge.cards/invite/keyforge"`,
		`Add to Discord`,
		`View Channels`, `Send Messages in Threads`, `Use Application Commands`,
		`d[deck name]`,
		`href="https://github.com/dmikalova/discord-bots"`,
	} {
		if !strings.Contains(page, s) {
			t.Errorf("the page has no %s", s)
		}
	}

	if strings.Contains(page, `noindex`) {
		t.Error("the page has a noindex")
	}
}

// The Discord bot page is on the apex host only.
func TestDiscordBotApexOnly(t *testing.T) {
	if w := get(t, "amasser.keyforge.cards", "/discord-bot"); w.Code != http.StatusNotFound {
		t.Errorf("amasser.keyforge.cards/discord-bot: %d", w.Code)
	}
}

// The tile and link preview pictures of the bot are served like the other
// previews.
func TestDiscordBotPreviews(t *testing.T) {
	for _, f := range []string{"discord-bot", "discord-bot-tile", "discord-bot-mask"} {
		w := get(t, "keyforge.cards", "/static/kfui/previews/"+f+".webp")
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/webp" {
			t.Errorf("%s: %d %s", f, w.Code, w.Header().Get("Content-Type"))
		}
	}
}
