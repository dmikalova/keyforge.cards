# keyforge.cards

Conventions for this repository. The vocabulary is in `CONTEXT.md`.

## Validation

Run `mage ci:fix && mage ci:check` before calling work done. It must print
`ALL GREEN`. The build step also fails when a `.templ` file changed without
`mage templ`.

Run `mage ui:check` before you push a change to a page or the CSS. It needs
Chrome. Look at the screenshots in `tmp/ui`. After a deploy, run
`mage ui:live`.

## Package layout

| Path                 | Role                                                      |
| -------------------- | --------------------------------------------------------- |
| `cmd/keyforge-cards` | The Cloud Run entrypoint                                  |
| `internal/server`    | The routes, the host routing and the crawler policy       |
| `internal/web`       | templ pages and the embedded static files                 |
| `uicheck`            | The browser checks of `mage ui:check` (its own Go module) |
| `theme/themes.json`  | The source of the shared themes                           |

## Rules

- **The host picks the site.** `amasser.keyforge.cards` gets the Amasser
  page. Every other host gets the landing page.
- **Keep the old URLs.** Other sites and link previews point at `/og.jpg`,
  `/favicon.svg` and `/theme/`. The pages load the versioned `/static/` copies.
- **Commit the generated templ code.** Run `mage templ` after editing a
  `.templ` file.
- **Do not edit the theme files by hand.** Run `mage theme:build`.
- **The crawler policy is shared.** The `robots` package of
  `github.com/dmikalova/mklv-ui` holds the policy. Change it there. Each
  host adds its own `Sitemap:` line.
- **Each host has its own sitemap.** `/sitemap.xml` lists the one page of the
  host. It has no `lastmod`, because the service has no real content date.
  Do not add a fake date.
- **Each page has one canonical link.** Use `web.Canonical`. The canonical
  URL is `https://`, the production host and the routed path. Use the host
  constant of the site, not the request host. Drop the query, because no
  query parameter picks the page content. `og:url` has the same value. A 404
  page has no canonical link.
