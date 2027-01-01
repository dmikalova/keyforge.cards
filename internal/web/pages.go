package web

import (
	"encoding/json"
	"html"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/layout"
)

// The production hosts of the two sites. The canonical links, the sitemaps
// and the robots.txt Sitemap lines use them, never the request host, so a
// Cloud Run *.run.app host does not leak.
const (
	LandingHost = "keyforge.cards"
	AmasserHost = "amasser.keyforge.cards"
)

// Canonical returns the canonical URL of a page: https, the production host
// and the routed path. No query parameter picks the content of these pages,
// so Canonical drops the whole query.
func Canonical(host, path string) string {
	return "https://" + host + path
}

// landingTitle is the title of the landing page in the search results.
const landingTitle = "keyforge.cards: KeyForge tools, mini games and a rules guide"

// LandingPage is what the landing page adds to the frame: the title, the
// canonical path, the link preview and the WebSite structured data. The
// layout makes the canonical URL from the site origin, which is
// Canonical(LandingHost, path).
func LandingPage(path string) layout.Page {
	return layout.Page{
		FullTitle: landingTitle,
		Path:      path,
		OG:        appOG(kfui.Landing, "keyforge.cards"),
		Head:      websiteLD(),
	}
}

// AmasserPage is what the Amasser page adds to the frame.
func AmasserPage(path string) layout.Page {
	return layout.Page{
		FullTitle: "Amasser · keyforge.cards",
		Path:      path,
		OG:        appOG(kfui.Amasser, "Amasser"),
	}
}

// AmasserSettingsPage is what the sync and settings page of Amasser (/sync)
// adds to the frame. The page works only with the extension, so search
// engines leave it out.
func AmasserSettingsPage() layout.Page {
	return layout.Page{
		FullTitle: "Amasser sync · keyforge.cards",
		Path:      "/sync",
		OG:        appOG(kfui.Amasser, "Amasser sync"),
		NoIndex:   true,
	}
}

// AmasserImportPage is what the import page of Amasser (/import) adds to the
// frame. The page works only with the extension, so search engines leave it
// out.
func AmasserImportPage() layout.Page {
	return layout.Page{
		FullTitle: "Import · Amasser · keyforge.cards",
		Path:      "/import",
		OG:        appOG(kfui.Amasser, "Import locations"),
		NoIndex:   true,
	}
}

// The files of the enhanced camera scanner: the barcode-detector script and
// the zxing-wasm reader that it loads, on this site (see VENDOR.md in
// static/js/vendor). The names carry the versions.
const (
	ScannerScript = "/static/js/vendor/barcode-detector-3.2.6.min.js"
	ScannerWasm   = "/static/js/vendor/zxing_reader-3.1.9.wasm"
)

// AmasserScanPage is what the scan page of Amasser (/scan) adds to the
// frame. The page works only with the extension, so search engines leave it
// out.
func AmasserScanPage() layout.Page {
	return layout.Page{
		FullTitle: "Scan decks · Amasser · keyforge.cards",
		Path:      "/scan",
		OG:        appOG(kfui.Amasser, "Scan decks"),
		NoIndex:   true,
	}
}

// appOG returns the link preview of an app with a title: the preview image
// of keyforge-ui, at its versioned URL on the host of the app.
func appOG(id, title string) layout.OG {
	a, _ := kfui.AppByID(id)
	o := a.OG()
	o.Title = title

	return o
}

// blankDecklist returns the URL of the deck list without a deck, the
// background of the Decks tile while its image loads.
func blankDecklist(s *layout.Site) string { return s.Files.Asset(kfui.DecklistBlankFile()) }

// tileURL returns the URL of the tile picture of an app: the live tile on
// the host of the app, or the static picture. The live tile is the tile of
// today (Chains and Bingo) or the random tile of the seed (Cards).
func tileURL(s *layout.Site, a kfui.App, seed int) string {
	if img, _, ok := a.LiveTile(seed); ok {
		return img
	}

	return s.Files.Asset(a.TileFile())
}

// websiteLD is the WebSite structured data of the landing page, with the
// sites of the registry as its parts.
func websiteLD() templ.Component {
	var parts []map[string]string

	for _, a := range kfui.Apps {
		// A page of this site (a Path) is not a site of the registry.
		if a.Group == "" || !a.IsSite() {
			continue
		}

		parts = append(parts, map[string]string{
			"@type":       "WebSite",
			"name":        a.Name,
			"url":         a.URL() + "/",
			"description": a.Description,
		})
	}

	b, err := json.Marshal(map[string]any{
		"@context":    "https://schema.org",
		"@type":       "WebSite",
		"name":        "keyforge.cards",
		"url":         Canonical(LandingHost, "/"),
		"description": landingDescription,
		"inLanguage":  "en",
		"hasPart":     parts,
	})
	if err != nil {
		return templ.NopComponent
	}

	// json.Marshal escapes <, > and &, so the text cannot end the script.
	return templ.Raw(`<script type="application/ld+json">` + string(b) + `</script>`)
}

// groupID is the id of a group heading, such as "keyforge-mini-games".
func groupID(g kfui.Group) string {
	return strings.ReplaceAll(strings.ToLower(string(g)), " ", "-")
}

// amasserSource is the repository of the Amasser extension.
func amasserSource() string {
	a, _ := kfui.AppByID(kfui.Amasser)

	return a.SourceURL()
}

// tileMask returns the URL of the alpha PNG of a tile picture, with the
// same seed as the picture.
func tileMask(s *layout.Site, a kfui.App, seed int) string {
	if _, mask, ok := a.LiveTile(seed); ok {
		return mask
	}

	return s.Files.Asset(a.TileMaskFile())
}

// tileImg is the img of a tile picture, with its alpha PNG as the CSS mask.
// The tiles of the first group load at once, and the others when they come
// near the screen. It is HTML from Go, not a templ element: templ escapes
// the & of a style value twice, and then the mask URL is not the picture
// URL.
func tileImg(s *layout.Site, a kfui.App, seed int, first bool) templ.Component {
	img, mask := html.EscapeString(tileURL(s, a, seed)), html.EscapeString(tileMask(s, a, seed))

	load := ""
	if first {
		load = ` fetchpriority="high"`
	}

	return templ.Raw(`<img class="preview-art" src="` + img +
		`" style="-webkit-mask-image:url(` + mask + `);mask-image:url(` + mask +
		`)" width="600" height="600" alt=""` + load + `>`)
}

// The sizes of the images of the tiles, as the attributes of their img: a
// card image of the fan, and the deck list image of the Decks tile.
var (
	cardWidth      = strconv.Itoa(kfui.CardImageWidth)
	cardHeight     = strconv.Itoa(kfui.CardImageHeight)
	decklistWidth  = strconv.Itoa(kfui.DecklistWidth)
	decklistHeight = strconv.Itoa(kfui.DecklistHeight)
)

// fanCards returns the card images of the fan of the Cards tile for a seed.
// Only the Cards tile has a fan. It returns nil for the other apps, and for
// an empty pool: then the Cards tile is the random tile picture of the
// gallery.
func fanCards(a kfui.App, seed int, cards func(int) []string) []string {
	if a.ID != kfui.Gallery || cards == nil {
		return nil
	}

	return cards(seed)
}

// PrivacyPage is what the privacy policy adds to the frame.
func PrivacyPage(path string) layout.Page {
	return layout.Page{
		FullTitle:   "Privacy · keyforge.cards",
		Description: "The privacy policy of the keyforge.cards sites: the cookies, the data in your browser, what the servers keep, and your account data.",
		Path:        path,
		OG:          appOG(kfui.Landing, "Privacy · keyforge.cards"),
	}
}

// TermsPage is what the terms of use add to the frame.
func TermsPage(path string) layout.Page {
	return layout.Page{
		FullTitle:   "Terms of use · keyforge.cards",
		Description: "The terms of use of the keyforge.cards fan sites and accounts.",
		Path:        path,
		OG:          appOG(kfui.Landing, "Terms of use · keyforge.cards"),
	}
}

// CreditsPage is what the credits page adds to the frame.
func CreditsPage(path string) layout.Page {
	return layout.Page{
		FullTitle:   "Credits · keyforge.cards",
		Description: "The credits of the keyforge.cards sites: Ghost Galaxy, the community sources and the tools.",
		Path:        path,
		OG:          appOG(kfui.Landing, "Credits · keyforge.cards"),
	}
}

// DiscordBotPath is the page of the KeyForge Discord bot on keyforge.cards.
const DiscordBotPath = "/discord-bot"

// Where the Discord bot is added from and where its code is.
const (
	discordBotInvite = "https://bots.keyforge.cards/invite/keyforge"
	discordBotSource = "https://github.com/dmikalova/discord-bots"
)

// DiscordBotPage is what the Discord bot page adds to the frame.
func DiscordBotPage(path string) layout.Page {
	return layout.Page{
		FullTitle:   "Discord Bot · keyforge.cards",
		Description: "The KeyForge Discord bot: look up cards and decks in your server with /card, /deck and [card name], and add it to your server.",
		Path:        path,
		OG:          appOG("discord-bot", "Discord Bot · keyforge.cards"),
	}
}

// localGroupsURL is the local groups page of Learn, and mapImage is the
// picture of its tile on the landing page.
const localGroupsURL = "https://learn.keyforge.cards/local"

var mapImage = kfui.ArtURL("map/kf-map.webp")

// groupHeading is the heading of a group on the landing page. The Learn
// group has the rules guide and the local groups, so its heading is
// "Play KeyForge".
func groupHeading(g kfui.Group) string {
	if g == kfui.GroupLearn {
		return "Play KeyForge"
	}

	return string(g)
}

// AccountPath is the account page of keyforge.cards: one page for the
// account and the settings of every site.
const AccountPath = "/account"

// AccountPage is what the account page adds to the frame.
func AccountPage() layout.Page {
	return layout.Page{
		FullTitle: "Account · keyforge.cards",
		Path:      AccountPath,
		OG:        appOG(kfui.Landing, "Account · keyforge.cards"),
		NoIndex:   true,
	}
}

// accountOrigin returns the origin of an app that the account page script
// calls, from the app list of keyforge-ui.
func accountOrigin(id string) string {
	a, _ := kfui.AppByID(id)

	return a.Origin()
}

// accountScript is the URL of the script of the account page.
func accountScript(s *layout.Site) string { return s.Files.Asset("js/account.js") }

// amasserSync is the sync page of the Amasser extension.
func amasserSync() string { return "https://" + AmasserHost + "/sync" }
