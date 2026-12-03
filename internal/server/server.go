// Package server holds the HTTP routes of keyforge.cards. One service serves
// two sites, chosen by the request host: the apex keyforge.cards and
// amasser.keyforge.cards.
package server

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/a-h/templ"
	"github.com/dmikalova/mklv-ui/robots"
	"github.com/dmikalova/mklv-ui/sitemap"
	"github.com/dmikalova/project-standards/web/compress"
	"github.com/dmikalova/project-standards/web/ratelimit"

	"github.com/dmikalova/keyforge.cards/internal/web"
)

// site is one of the sites that the service serves. host is its production
// host. Each site has its own page, link preview, robots.txt and sitemap.
type site struct {
	host    string
	page    func(canonical string) templ.Component
	og      http.Handler
	robots  http.Handler
	sitemap http.Handler
}

// newSite returns the site of a production host. The crawler policy is the
// shared mklv-ui policy with the Sitemap line of the host. The sitemap has
// the one page of the site and no lastmod: the binary has no real date of
// the content.
func newSite(host string, page func(string) templ.Component, og http.Handler) site {
	return site{
		host:    host,
		page:    page,
		og:      og,
		robots:  robots.Handler(robots.Sitemap("https://" + host + sitemap.Path)),
		sitemap: sitemap.Handler(sitemap.Static(sitemap.URL{Loc: web.Canonical(host, "/")})),
	}
}

// Server serves the keyforge.cards sites.
type Server struct {
	log   *slog.Logger
	sites map[string]site
}

// New returns a Server. A nil logger means slog.Default.
func New(log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}

	return &Server{
		log: log,
		sites: map[string]site{
			"keyforge": newSite(
				web.LandingHost,
				web.Landing,
				web.FileHandler("img/keyforge-og.jpg"),
			),
			"amasser": newSite(
				web.AmasserHost,
				web.Amasser,
				web.FileHandler("img/amasser-og.jpg"),
			),
		},
	}
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /og.jpg", s.og)
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("GET /robots.txt", s.serveRobots)
	mux.HandleFunc("GET "+sitemap.Path, s.serveSitemap)
	mux.HandleFunc("GET "+sitemap.PartPattern, s.serveSitemap)
	mux.Handle("GET /favicon.svg", web.FileHandler("img/favicon.svg"))
	// Every site serves the shared theme files at /theme/, the URLs from
	// before the move to Go. The pages load the versioned copies.
	mux.Handle("GET /theme/theme.css", web.FileHandler("css/theme.css"))
	mux.Handle("GET /theme/theme.js", web.FileHandler("js/theme.js"))
	mux.Handle("GET /static/", web.StaticHandler())

	return ratelimit.Wrap(compress.Wrap(securityHeaders(mux), compress.Default), ratelimit.Default)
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

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	site := s.siteOf(r)

	page := site.page(web.Canonical(site.host, r.URL.Path))
	if err := page.Render(r.Context(), w); err != nil {
		s.log.Warn("render the page", "error", err)
	}
}

func (s *Server) og(w http.ResponseWriter, r *http.Request) {
	s.siteOf(r).og.ServeHTTP(w, r)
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

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
