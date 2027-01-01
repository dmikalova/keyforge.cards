package web

import (
	"time"

	"github.com/dmikalova/mklv-ui/layout"
	"github.com/dmikalova/mklv-ui/legal"
)

// Legal is the privacy policy and the terms of use of all the
// keyforge.cards sites. The legal package of mklv-ui has the common text.
// Keep it true: change it in the same change as a new cookie, a new storage
// key or new server data on any site (project-standards ADR 0012).
var Legal = mustLegal(legal.Config{
	Name:    LandingHost,
	Changed: time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
	Sites: []string{
		"keyforge.cards", "Learn", "Decks", "Cards", "KeyFordle", "Chains", "Bingo",
		"the Amasser page",
	},
	Intro:    "One person makes and runs these free fan sites.",
	Links:    []layout.Link{{URL: "/credits", Label: "Credits"}},
	Home:     layout.Link{URL: "/", Label: "All KF Cards sites"},
	Email:    "support@keyforge.cards",
	Feedback: true,

	ThemeCookie: "kf-theme",
	Cookies: []legal.Cookie{
		{
			Names:    []string{"kf-lang"},
			Sites:    "Cards, Decks",
			Purpose:  "The card language that you chose",
			Lifetime: "1 year",
		},
		legal.TimeZoneCookie("KeyFordle, Chains, Bingo"),
		legal.GateCookie("Cards, Decks"),
	},
	Storage: []legal.Item{
		{Name: "KeyFordle:", Text: "your guesses of each day, and a mark for each finished game."},
		{Name: "Chains:", Text: "your guesses and the card order of each puzzle."},
		{Name: "Bingo:", Text: "the spots that you marked on each board."},
		{
			Name: "KeyFordle, Chains and Bingo:",
			Text: "a mark for the day in the session storage, so that the page loads again only " +
				"once when your day changes.",
		},
		{
			Name: "Learn:",
			Text: "the guide chapters that you finished. If you ask for the groups near you, your " +
				"location stays in your browser. The page sorts the groups there and sends nothing.",
		},
		{
			Name: "Cards:",
			Text: "the card size that you chose, and whether you saw the quick examples of the " +
				"first visit or chose to see them on each visit.",
		},
		{Name: "Cards and Decks:", Text: "the order of the values in the search filters."},
		{
			Name: "Amasser:",
			Text: "the version of the Amasser extension that the page last found in " +
				"`amasser-seen`. If the page cannot find the extension later, it tells you how to " +
				"turn the extension on again. The camera scanner that you chose (built-in, " +
				"enhanced or automatic) is in `scan-scanner`. The camera pictures stay in your " +
				"browser: the page reads the deck code from them and sends no picture anywhere.",
		},
	},
	StorageNote: "KeyFordle and Chains send your guesses to the server to check them. KeyFordle " +
		"also sends your past results to show your stats. The server does not keep them.",
	PageViews: "login.keyforge.cards",
	Server: []legal.Item{
		{
			Name: "Feedback and support email.",
			Text: "A feedback message goes to a private inbox in the account database, with the " +
				"address of the page. Only the maintainer reads it. A group that you send on Learn " +
				"goes there too, and we read it before it goes on the public list. An email to " +
				"support@keyforge.cards goes to the same inbox, with your email address. Amazon SES " +
				"receives the email and keeps a copy in Amazon S3 for one year. If you are signed in " +
				"and ask for a follow-up, the message keeps your account ID until you delete your " +
				"account. The maintainer gets a notice in a private Discord channel with the title " +
				"of the message, but not the text or your address. If the inbox does not work, the " +
				"full feedback message goes to that channel. We delete a message one year after we " +
				"finish with it.",
		},
		{
			Name: "KeyFordle and Chains:",
			Text: "the puzzle of each day and the totals of the finished games. The totals hold " +
				"no data about you.",
		},
		{
			Name: "Bingo:",
			Text: "each week's board and each random board, with no data about you.",
		},
		{
			Name: "Decks:",
			Text: "the ID of a deck that you refresh, or of a deck that is not indexed yet, goes " +
				"in the queue of decks to read from the Master Vault.",
		},
	},
	Accounts: &legal.Accounts{
		Host:         "login.keyforge.cards",
		Page:         Canonical(LandingHost, AccountPath),
		CookiePrefix: "kf_",
		Avatar:       "card art avatar",
		Role:         "rulings judge",
		Shared:       "what you share on Decks",
		Items: []legal.Item{
			{Text: "A connection of the Amasser extension is a session too: your account page " +
				"lists it, and you can end it there."},
			{Text: "Your settings for every site, when you change them while signed in: your " +
				"theme, your dark or light mode, and whether the search help of the Cards site " +
				"opens on each visit. They follow you to each browser where you sign in. The data " +
				"download has them."},
			{Text: "Each feedback message for which you ask a follow-up, with your account ID. " +
				"The data download has these messages. A delete of your account removes the " +
				"account ID from them."},
		},
		SiteData:  "your deck data from Decks",
		Ecosystem: layout.Link{URL: "https://mklv.tech", Label: "mklv.tech"},
		Sections:  []legal.Section{{Title: "Decks", Body: decksPrivacy()}},
	},
	Companies: "The card images and the icons come from our Google Cloud Storage bucket, so " +
		"Google gets the request of each image. The game data and the account data are in " +
		"Postgres at Supabase. The feedback and the support email are in Postgres too. Discord " +
		"gets a notice of each new message.",

	Sections: []legal.Section{
		{Title: "Amasser", Body: amasserPrivacy()},
		{Title: "KF Cards Discord bot", Body: botPrivacy()},
	},
	Terms: []legal.Section{{Title: "A fan project", Body: fanProject()}},
})

func mustLegal(c legal.Config) *legal.Pages {
	p, err := legal.New(c)
	if err != nil {
		panic(err) // The facts are fixed at build time.
	}

	return p
}
