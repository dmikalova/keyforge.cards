// Package server holds the HTTP routes of keyforge.cards. One service serves
// two sites, chosen by the request host: the apex keyforge.cards and
// amasser.keyforge.cards.
package server

import (
	_ "embed"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/a-h/templ"
	"github.com/dmikalova/project-standards/web/compress"
	"github.com/dmikalova/project-standards/web/ratelimit"

	"github.com/dmikalova/keyforge.cards/internal/web"
)

// robotsTxt is the crawler policy. It is shared by the mklv services, so
// change it in all of them together.
//
//go:embed robots.txt
var robotsTxt []byte

// site is one of the sites that the service serves.
type site struct {
	page templ.Component
	og   http.Handler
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
			"keyforge": {web.Landing(), web.FileHandler("img/keyforge-og.jpg")},
			"amasser":  {web.Amasser(), web.FileHandler("img/amasser-og.jpg")},
		},
	}
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /og.jpg", s.og)
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("GET /robots.txt", robots)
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

	if err := s.siteOf(r).page.Render(r.Context(), w); err != nil {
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

// robots serves the crawler policy.
func robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(robotsTxt)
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
