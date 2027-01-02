# keyforge.cards

Conventions for this repository. The vocabulary is in `CONTEXT.md`.

## Validation

Run `mage ci:fix && mage ci:check` before calling work done. It must print
`ALL GREEN`. The build step also fails when a `.templ` file changed without
`mage templ`.

Run `mage ui:check` before you push a change to a page or the CSS. It needs
Chrome. Look at the screenshots in `tmp/ui`. After a deploy, run
`mage ui:live`.

A local `mage ui:check` sends no request to a live site. Chrome sends each
request to a keyforge.cards host to the guard in `uicheck/liveguard.go`. The
guard answers a stub URL, such as `/api/view` of login, and blocks every
other live request. A blocked request fails the check. Add a stub in
`uicheck/stubs.go` for a new live URL of a page. Do not add a stub for
`/api/me` of login: a signed-out page has no sign-in hint cookie, so it must
not ask it. The check fails on a request to it, local or live.

## Test sign-in

`mage dev` and `mage ui:check` build with `-tags devsignin`
(`cmd/keyforge-cards/devsignin.go`, the package `clienttest` of login) and
run with `-dev-sign-in`. `/dev/sign-in?as=user|other|admin|roles&next=/path`
then signs a test person in, on a loopback host only. Use it to check the
signed-in pages. The production binary and the image have no flag and no code of
it, and the route is never registered. `-dev-sign-in` refuses to start on
Cloud Run, with `FEEDBACK_INBOX_URL` set, or with the mounted secrets file
(`refuseLive`). Keep every reference to `clienttest` behind the tag.
`ci:check` builds, vets and tests the tagged code (`devSignInBuild`). The
untagged test `TestNoDevSignInByDefault` proves the route is off by default.

## Package layout

| Path                 | Role                                                      |
| -------------------- | --------------------------------------------------------- |
| `cmd/keyforge-cards` | The Cloud Run entrypoint                                  |
| `internal/server`    | The routes, the host routing and the crawler policy       |
| `internal/web`       | The sites, templ pages and the embedded static files      |
| `uicheck`            | The browser checks of `mage ui:check` (its own Go module) |

## Rules

- **Use a new browser feature as an enhancement.** A Baseline Newly available
  feature is allowed if the page still works without it. Do not add a
  polyfill. Do not use a feature that only one browser engine has.
  The scan page does this: it reads with the vendored reader
  (barcode-detector with zxing-wasm) in every browser, and falls back to the
  `BarcodeDetector` of the browser when that reader does not load. The typed
  code and a USB scanner work with neither.
- **The host picks the site.** `amasser.keyforge.cards` gets the Amasser
  page. Every other host gets the landing page.
- **The Amasser settings page keeps nothing.** `/settings` on the Amasser
  host talks to the extension through the window messages of its content
  script (`static/js/amasser.js`). The page never sees a token: the
  extension gets its keyforge.cards token itself. The page has a noindex
  and is not in the sitemap. `mage ui:check` checks it with a fake bridge.
- **The Discord bot page is on the apex host only.** `/discord-bot` has its own
  route (a keyforge-ui app with a `Path` gets no redirect, see `IsSite`) and is
  in the sitemap. The landing page has no tile for it: the last section,
  "More tools", links to it from its keyforge-ui app with the Discord logo
  (`static/img/discord.svg`, its color is in the file, not in the CSS). The
  section is for everyone. Only its Admin link needs the admin role.
- **The legal pages cover every keyforge.cards site.** `/privacy` and
  `/terms` are on the apex host only. Keep the privacy policy true: change
  it in the same change as a new cookie, storage key or server data on any
  site or in login. `internal/web/legal.go` has the facts, and
  `internal/web/legal.templ` has the sections. Change `Changed` with each
  change to either text. The common text is in the `legal` package of
  mklv-ui: change it there.
- **The frame and the themes come from keyforge-ui and mklv-ui.** Do not
  add a header, a footer, a dialog or a theme file here. `kfui.NewSite`
  gives each site its frame. Change the house themes and the app registry
  in keyforge-ui, and the components in mklv-ui.
- **Use theme roles for colors.** The CSS has no color value. So each page
  looks right in each theme, in dark and in light.
- **The landing page reads the app registry.** Add or rename an app in
  keyforge-ui `Apps`, not here.
- **Keep the old URLs.** Other sites and link previews point at `/og.jpg` (a redirect to
  `/og.webp`),
  `/favicon.svg`, `/theme/theme.css` and `/theme/theme.js`. The theme URLs
  and the favicon serve the files of the theme bundle. The Go tests and
  `mage ui:check` check each old URL.
- **Commit the generated templ code.** Run `mage templ` after editing a
  `.templ` file.
- **The crawler policy is shared.** The `robots` package of
  `github.com/dmikalova/mklv-ui` holds the policy. Change it there. Each
  host adds its own `Sitemap:` line.
- **Each host has its own sitemap.** `/sitemap.xml` lists the public pages of the
  host. It has no `lastmod`, because the service has no real content date.
  Do not add a fake date.
- **Each page has one canonical link.** Use `web.Canonical`. The canonical
  URL is `https://`, the production host and the routed path. Use the host
  constant of the site, not the request host. Drop the query, because no
  query parameter picks the page content. `og:url` has the same value. A 404
  page has no canonical link.
