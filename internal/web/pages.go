package web

import (
	"encoding/json"
	"strings"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/icons"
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
		OG: layout.OG{
			Title:    "keyforge.cards",
			Image:    Canonical(LandingHost, "/og.jpg"),
			ImageAlt: "keyforge.cards: KeyForge tools",
		},
		Head: websiteLD(),
	}
}

// AmasserPage is what the Amasser page adds to the frame.
func AmasserPage(path string) layout.Page {
	return layout.Page{
		FullTitle: "Amasser · keyforge.cards",
		Path:      path,
		OG: layout.OG{
			Title:    "Amasser",
			Image:    Canonical(AmasserHost, "/og.jpg"),
			ImageAlt: "Amasser: sync KeyForge decks from Master Vault",
		},
	}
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

// groupID is the id of a group heading, such as "mini-games".
func groupID(g kfui.Group) string {
	return strings.ReplaceAll(strings.ToLower(string(g)), " ", "-")
}

// amasserSource is the repository of the Amasser extension.
func amasserSource() string {
	a, _ := kfui.AppByID(kfui.Amasser)

	return a.SourceURL()
}

// motifs are the icons of the apps on their previews.
var motifs = map[string]func(...icons.Option) templ.Component{
	kfui.Learn:     icons.Help,
	kfui.Decks:     icons.Copy,
	kfui.Gallery:   icons.Search,
	kfui.Amasser:   icons.Download,
	kfui.KeyFordle: icons.Today,
	kfui.Chains:    icons.Shuffle,
	kfui.Bingo:     icons.Calendar,
}

// motif is the icon of an app on its preview.
func motif(id string) templ.Component {
	f, ok := motifs[id]
	if !ok {
		f = icons.Info
	}

	return f(icons.Size(44))
}
