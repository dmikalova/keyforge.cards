// Package web renders the pages and holds the embedded static files.
package web

import (
	"embed"
	"io/fs"
	"slices"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/layout"
)

//go:embed static
var embedded embed.FS

// Static is the static file tree of the two sites: the CSS and the link
// preview images.
var Static = func() fs.FS {
	sub, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err) // The embed directive guarantees the directory.
	}

	return sub
}()

// The frames of the two sites. kfui.NewSite gives each one the header, the
// dialogs, the house themes and the static files. The About dialog gets
// the Ghost Galaxy disclaimer and the source link of the app.
var (
	// LandingSite is the frame of the landing page at keyforge.cards.
	LandingSite = mustSite(kfui.Site{
		App:         kfui.Landing,
		Static:      Static,
		Title:       "keyforge.cards",
		Description: landingDescription,
		Intro:       landingAbout(),
		Styles:      []string{"css/base.css", "css/keyforge.css"},
	})
	// AmasserSite is the frame of the Amasser page at amasser.keyforge.cards.
	// Its source link is the repository of the extension.
	AmasserSite = mustSite(kfui.Site{
		App:         kfui.Amasser,
		Static:      Static,
		Title:       "Amasser · keyforge.cards",
		Description: amasserDescription,
		Intro:       amasserAbout(),
		Styles:      []string{"css/base.css", "css/amasser.css"},
	})
)

func mustSite(s kfui.Site) *layout.Site {
	site, err := kfui.NewSite(s)
	if err != nil {
		panic(err) // The themes and the app IDs are fixed at build time.
	}

	return site
}

// WithFeedback returns a copy of s with the feedback form on or off. The
// privacy section names the feedback only if the form is on.
func WithFeedback(s *layout.Site, on bool) *layout.Site {
	c := *s
	c.Feedback = on
	c.About.Privacy.Server = slices.DeleteFunc(
		slices.Clone(c.About.Privacy.Server),
		func(l string) bool { return l == kfui.ServerFeedback },
	)

	if on {
		c.About.Privacy.Server = append(c.About.Privacy.Server, kfui.ServerFeedback)
	}

	return &c
}

// The titles and the descriptions of the pages, for the search results and
// the link previews.
const (
	landingDescription = "Free fan-made KeyForge sites: learn to play, search every card " +
		"and deck, sync your decks with Amasser, and play KeyFordle, Chains and Bingo."
	amasserDescription = "An unofficial browser extension that collects KeyForge decks from " +
		"your Master Vault account and syncs them to Decks of KeyForge or The Crucible Online."
)
