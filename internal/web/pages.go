package web

import (
	"encoding/json"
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

// appOG returns the link preview of an app with a title: the preview image
// of keyforge-ui, at its versioned URL on the host of the app.
func appOG(id, title string) layout.OG {
	a, _ := kfui.AppByID(id)
	o := a.OG()
	o.Title = title

	return o
}

// tileURL returns the URL of the tile picture of an app: the live tile on
// the host of the app, or the static picture. The live tile is the tile of
// today (Chains and Bingo) or the random tile of the seed (Decks and Cards).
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
		if a.Group == "" {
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

// tileMask is the style of a tile picture: its alpha PNG as the CSS mask,
// with the same seed as the picture.
func tileMask(s *layout.Site, a kfui.App, seed int) templ.SafeCSS {
	u := s.Files.Asset(a.TileMaskFile())
	if _, mask, ok := a.LiveTile(seed); ok {
		u = mask
	}

	return templ.SafeCSS("-webkit-mask-image:url(" + u + ");mask-image:url(" + u + ")")
}
