package web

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
