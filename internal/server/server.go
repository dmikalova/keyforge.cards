// Package server holds the HTTP routes of keyforge.cards. One service serves
// two sites, chosen by the request host: the apex keyforge.cards and
// amasser.keyforge.cards.
package server

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/login/client"
	"github.com/dmikalova/mklv-ui/feedback"
	"github.com/dmikalova/mklv-ui/httpx"
	"github.com/dmikalova/mklv-ui/layout"
	"github.com/dmikalova/mklv-ui/legal"
	"github.com/dmikalova/mklv-ui/pwa"
	"github.com/dmikalova/mklv-ui/ratelimit"
	"github.com/dmikalova/mklv-ui/robots"
	"github.com/dmikalova/mklv-ui/sitemap"
	"github.com/dmikalova/project-standards/web/compress"

	"github.com/dmikalova/keyforge.cards/internal/tilecards"
	"github.com/dmikalova/keyforge.cards/internal/web"
)

// site is one of the sites that the service serves. host is its production
// host. Each site has its own frame, page, link preview, robots.txt and
// sitemap.
type site struct {
	host    string
	frame   *layout.Site
	page    func(s *layout.Site, p layout.Page) templ.Component
	meta    func(path string) layout.Page
	og      http.Handler
	robots  http.Handler
	sitemap http.Handler
}

// newSite returns the site of a production host. The crawler policy is the
// shared mklv-ui policy with the Sitemap line of the host. The sitemap has
// the one page of the site and no lastmod: the binary has no real date of
// the content.
func newSite(
	host string,
	frame *layout.Site,
	page func(*layout.Site, layout.Page) templ.Component,
	meta func(string) layout.Page,
	og string,
	more ...string,
) site {
	urls := []sitemap.URL{{Loc: web.Canonical(host, "/")}}
	for _, path := range more {
		urls = append(urls, sitemap.URL{Loc: web.Canonical(host, path)})
	}

	return site{
		host:  host,
		frame: frame,
		page:  page,
		meta:  meta,
		og:    frame.Files.File(og),
		robots: robots.Handler(
			robots.Extra("Allow: /og.jpg"),
			robots.Extra("Allow: /og.webp"),
			robots.Sitemap("https://"+host+sitemap.Path),
		),
		sitemap: sitemap.Handler(sitemap.Static(urls...)),
	}
}

// Server serves the keyforge.cards sites.
type Server struct {
	log      *slog.Logger
	feedback *feedback.Handler
	reports  *Reports
	cards    *tilecards.Pool
	randomOG *randomOG
	sites    map[string]site
	// devSignIn is the test sign-in of a local run. Nil, as in every
	// production build, leaves /dev/sign-in a 404.
	devSignIn http.Handler
}

// New returns a Server. A nil logger means slog.Default.
func New(log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}

	s := &Server{log: log}
	s.setSites()

	return s
}

// WithFeedback turns on the feedback form, which posts to h. A handler that
// is not enabled leaves the form off.
func (s *Server) WithFeedback(h *feedback.Handler) *Server {
	s.feedback = h
	s.setSites()

	return s
}

// WithDevSignIn serves h at /dev/sign-in. Only the build with the tag
// devsignin calls it (cmd/keyforge-cards/devsignin.go).
func (s *Server) WithDevSignIn(h http.Handler) *Server {
	s.devSignIn = h

	return s
}

// WithReports turns on POST /api/report, the error reports of Amasser.
func (s *Server) WithReports(r *Reports) *Server {
	s.reports = r

	return s
}

// WithTileCards sets the card pool of the Cards tile. Without a pool, or
// with an empty one, the Cards tile is the random tile picture of the
// gallery.
func (s *Server) WithTileCards(p *tilecards.Pool) *Server {
	s.cards = p
	s.randomOG = newRandomOG(p.Pick)
	s.setSites()

	return s
}

// setSites makes the two sites, with the feedback form on if the handler is
// enabled.
func (s *Server) setSites() {
	on := s.feedback.Enabled()
	s.sites = map[string]site{
		"keyforge": newSite(
			web.LandingHost,
			web.WithFeedback(web.LandingSite, on),
			func(f *layout.Site, p layout.Page) templ.Component {
				return web.Landing(f, p, s.cards.Pick)
			},
			web.LandingPage,
			previewFile(kfui.Landing),
			web.DiscordBotPath,
			"/credits",
		),
		"amasser": newSite(
			web.AmasserHost,
			web.WithFeedback(web.AmasserSite, on),
			web.Amasser,
			web.AmasserPage,
			previewFile(kfui.Amasser),
		),
	}
}

// Feedback returns the handler of the feedback form. On Cloud Run it sends
// each message to the admin inbox, with the Discord webhook as the fallback
// (feedback.NewSender). Elsewhere it posts to the Discord webhook, and an
// empty webhook turns the form off. A nil auth is the login client of the
// live site.
func Feedback(webhook string, log *slog.Logger, auth *client.Client) *feedback.Handler {
	if auth == nil {
		auth = client.New(client.Config{})
	}

	return feedback.New(feedback.Config{
		Site:     web.LandingHost,
		Identify: identify(auth),
		Sender:   feedback.NewSender(webhook),
		Logger:   log,
	})
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// Both sites share the static files and the themes.
	files := web.LandingSite.Files

	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /settings", s.amasserSettingsMoved)
	mux.HandleFunc("GET /sync", s.amasserSettings)
	mux.HandleFunc("GET /scan", s.amasserScan)
	mux.HandleFunc("GET /import", s.amasserImport)
	mux.HandleFunc("GET "+web.AccountPath, s.account)
	mux.HandleFunc("GET "+legal.PrivacyPath, s.legal(web.Legal.Privacy, web.PrivacyPage))
	mux.HandleFunc("GET "+legal.TermsPath, s.legal(web.Legal.Terms, web.TermsPage))
	mux.HandleFunc("GET /credits", s.legal(web.Credits, web.CreditsPage))
	mux.HandleFunc("GET "+web.DiscordBotPath, s.legal(web.DiscordBot, web.DiscordBotPage))
	mux.HandleFunc("GET /og.webp", s.og)
	mux.HandleFunc("GET /og.jpg", ogMoved)
	for _, a := range kfui.Apps {
		// An app with a Path is a page of this site, such as /discord-bot, so it
		// has its own route and no redirect.
		if a.ID != kfui.Landing && a.IsSite() {
			mux.Handle("GET /"+a.ID, appRedirect(a))
		}
	}
	// The installed app manifest and its icons. A route that cannot be built
	// is a build mistake, so it stops the start.
	if err := kfui.MountPWA(mux, kfui.Landing); err != nil {
		panic("server: mount the PWA manifest: " + err.Error())
	}
	// This server also serves amasser.keyforge.cards (siteOf), so that host
	// needs the association file that opts it into the app. The landing
	// page gets the same file, which it does not need and does not hurt.
	mux.Handle("GET "+pwa.AssociationPath, pwa.Association(kfui.PWAFullID(), "/"))

	mux.HandleFunc("GET "+RandomOGPath, s.serveRandomOG)
	mux.HandleFunc("GET /health", health)
	if s.devSignIn != nil {
		mux.Handle("GET /dev/sign-in", s.devSignIn)
	}

	mux.HandleFunc("GET /robots.txt", s.serveRobots)
	mux.HandleFunc("GET "+sitemap.Path, s.serveSitemap)
	mux.HandleFunc("GET "+sitemap.PartPattern, s.serveSitemap)
	// The vendored scanner files are precompressed, so they have their own route.
	mux.Handle("GET "+VendorPath, newVendorFiles(web.Static))
	mux.Handle("GET /static/", files.Handler())
	mux.Handle("GET /favicon.svg", files.File(web.LandingSite.Theme.DefaultFavicon()))
	// The theme files at /theme/ are the URLs from before the move to Go.
	// Other sites can still load them. They are the files of the theme
	// bundle, so they stay current.

	if s.feedback.Enabled() {
		mux.Handle("POST /api/feedback", s.feedback)
	} else {
		mux.HandleFunc("POST /api/feedback", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "feedback is off", http.StatusServiceUnavailable)
		})
	}

	if s.reports != nil {
		mux.Handle("POST /api/report", s.reports)
	}

	// Every other path gets the 404 page: the page of the site with a notice.
	mux.Handle("GET /", s.notFound())

	// Headers is the outer wrap, so the redirects get the headers too.
	// Accept-CH makes the browser send its color scheme with the manifest
	// request, so the manifest follows a reader in the mode System.
	h := httpx.Headers(
		wwwRedirect(httpx.TrimSlash(mux)),
		httpx.WithFunc("X-Robots-Tag", robotsTag),
		httpx.With("Accept-CH", kfui.PWAClientHint),
	)

	return ratelimit.Wrap(compress.Wrap(h, compress.Default), "/theme/")
}

// wwwRedirect sends each request to www.keyforge.cards to the same path on
// keyforge.cards, so the apex stays the one canonical host.
func wwwRedirect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}

		if host != "www."+web.LandingHost {
			next.ServeHTTP(w, r)

			return
		}

		u := *r.URL
		u.Scheme = "https"
		u.Host = web.LandingHost
		http.Redirect(w, r, u.String(), http.StatusMovedPermanently)
	})
}

// siteOf returns the site of the request host. The amasser subdomain gets
// the Amasser page; every other host gets the landing page.
func (s *Server) siteOf(r *http.Request) site {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}

	sub, _, _ := strings.Cut(host, ".")
	if sub == "amasser" {
		return s.sites["amasser"]
	}

	return s.sites["keyforge"]
}

// page serves the page of the site. A cache must ask again before it reuses
// the page, because each render of the landing page has new random tiles.
func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")

	site := s.siteOf(r)
	p := site.meta(r.URL.Path)

	// The landing page shows other cards in each new link preview, as its
	// Cards tile does.
	if site.host == web.LandingHost && r.URL.Path == "/" && s.cards.Pick(0) != nil {
		p.OG.Image = "https://" + web.LandingHost + RandomOGPath + "?" +
			kfui.TileSeedParam + "=" + strconv.Itoa(kfui.RandomTileSeed())
	}

	if err := site.page(site.frame, p).Render(r.Context(), w); err != nil {
		s.log.Warn("render the page", "error", err)
	}
}

// serveRandomOG serves the random link preview of the landing page.
func (s *Server) serveRandomOG(w http.ResponseWriter, r *http.Request) {
	if s.randomOG == nil || s.siteOf(r).host != web.LandingHost {
		http.NotFound(w, r)

		return
	}

	s.randomOG.ServeHTTP(w, r)
}

// legal returns the handler of a static page of the landing site: the
// privacy policy, the terms of use and the Discord bot page. Only the apex
// host serves them. Another host gets its 404 page.
func (s *Server) legal(
	page func(*layout.Site, layout.Page) templ.Component,
	meta func(string) layout.Page,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		site := s.siteOf(r)
		if site.host != web.LandingHost {
			s.notFound().ServeHTTP(w, r)

			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")

		if err := page(site.frame, meta(r.URL.Path)).Render(r.Context(), w); err != nil {
			s.log.Warn("render the page", "error", err)
		}
	}
}

// amasserSettings serves the settings page of the Amasser extension on the
// Amasser host. Another host gets its 404 page.
func (s *Server) amasserSettings(w http.ResponseWriter, r *http.Request) {
	site := s.siteOf(r)
	if site.host != web.AmasserHost {
		s.notFound().ServeHTTP(w, r)

		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")

	if err := web.AmasserSettings(site.frame, web.AmasserSettingsPage()).
		Render(r.Context(), w); err != nil {
		s.log.Warn("render the page", "error", err)
	}
}

// amasserScan serves the scan page of the Amasser extension on the Amasser
// host. Another host gets its 404 page. The page keeps nothing: it asks the
// extension for the queue. The old links /scan?refile=1 land here too.
func (s *Server) amasserScan(w http.ResponseWriter, r *http.Request) {
	site := s.siteOf(r)
	if site.host != web.AmasserHost {
		s.notFound().ServeHTTP(w, r)

		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")

	if err := web.AmasserScan(site.frame, web.AmasserScanPage()).
		Render(r.Context(), w); err != nil {
		s.log.Warn("render the page", "error", err)
	}
}

// amasserImport serves the import page of the Amasser extension on the
// Amasser host. Another host gets its 404 page. The page keeps nothing: the
// file goes to the extension.
func (s *Server) amasserImport(w http.ResponseWriter, r *http.Request) {
	site := s.siteOf(r)
	if site.host != web.AmasserHost {
		s.notFound().ServeHTTP(w, r)

		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")

	if err := web.AmasserImport(site.frame, web.AmasserImportPage()).
		Render(r.Context(), w); err != nil {
		s.log.Warn("render the page", "error", err)
	}
}

// account serves the account page on keyforge.cards. The Amasser host has
// none.
func (s *Server) account(w http.ResponseWriter, r *http.Request) {
	site := s.siteOf(r)
	if site.host != web.LandingHost {
		s.notFound().ServeHTTP(w, r)

		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")

	if err := web.Account(site.frame, web.AccountPage()).Render(r.Context(), w); err != nil {
		s.log.Warn("render the page", "error", err)
	}
}

// amasserSettingsMoved sends the old settings page of Amasser to /sync. The
// options link of older extensions opens /settings.
func (s *Server) amasserSettingsMoved(w http.ResponseWriter, r *http.Request) {
	if s.siteOf(r).host != web.AmasserHost {
		s.notFound().ServeHTTP(w, r)

		return
	}

	http.Redirect(w, r, "/sync", http.StatusFound)
}

func (s *Server) og(w http.ResponseWriter, r *http.Request) {
	s.siteOf(r).og.ServeHTTP(w, r)
}

// ogMoved redirects the old JPEG preview URL, which shared links still use.
func ogMoved(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/og.webp", http.StatusMovedPermanently)
}

// appRedirect sends a site name, such as /learn, to the home page of the
// site, so a typed or guessed link works.
func appRedirect(a kfui.App) http.Handler {
	return http.RedirectHandler(a.URL()+"/", http.StatusMovedPermanently)
}

func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "OK")
}

// serveRobots serves the crawler policy of the request host.
func (s *Server) serveRobots(w http.ResponseWriter, r *http.Request) {
	s.siteOf(r).robots.ServeHTTP(w, r)
}

// serveSitemap serves the sitemap of the request host.
func (s *Server) serveSitemap(w http.ResponseWriter, r *http.Request) {
	s.siteOf(r).sitemap.ServeHTTP(w, r)
}

// robotsTag is the X-Robots-Tag of a request: the shared policy, with no
// extra noindex paths.
func robotsTag(r *http.Request) string { return robots.Tag(r) }

// previewFile returns the static name of the link preview of an app, from
// keyforge-ui. /og.webp serves it.
func previewFile(id string) string {
	a, _ := kfui.AppByID(id)

	return a.PreviewFile()
}

// notFound serves the 404 page: the page of the request host with the "Page
// not found" notice, at the path that the reader asked for.
func (s *Server) notFound() http.Handler { return layout.NotFoundView(http.HandlerFunc(s.page)) }
