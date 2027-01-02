# keyforge.cards

The landing pages for keyforge.cards and its subdomains.

## Sites

One Cloud Run service serves two sites. It picks the site from the request
host:

- **keyforge.cards**: the index of the KeyForge sites, in groups.
- **amasser.keyforge.cards**: the page of the Amasser browser extension.

Any other host gets the keyforge.cards page.

## Routes

| Route              | Purpose                                              |
| ------------------ | ---------------------------------------------------- |
| `/`                | The page of the host's site                          |
| `/og.webp`         | The link preview image of the host's site            |
| `/privacy`         | The privacy policy of all the sites (apex host only) |
| `/terms`           | The terms of use of all the sites (apex host only)   |
| `/credits`         | The credits of all the sites (apex host only)        |
| `/favicon.svg`     | The favicon of the default theme                     |
| `/theme/theme.css` | The theme CSS, at the URL from before the Go app     |
| `/theme/theme.js`  | The theme script, at the URL from before the Go app  |
| `/static/`         | The versioned static files and the theme bundle      |
| `/robots.txt`      | The crawler policy: search engines yes, AI no        |
| `/sitemap.xml`     | The sitemap of the host's site                       |
| `/api/feedback`    | The feedback form. 503 without the Discord webhook   |
| `/health`          | The health check                                     |

Every other path gets the 404 page of the host's site.

## Development

The site is Go and [templ](https://templ.guide). It needs Go and
[mage](https://magefile.org).

```bash
# Run the site on port 8080, with the test sign-in and the fixture card pool
mage dev

# Run it without the test sign-in
go run ./cmd/keyforge-cards

# Write the Go code of the .templ files again (commit the result)
mage templ

# Format, then run every check
mage ci:fix && mage ci:check

# Check both sites in headless Chrome, locally and live
mage ui:check
mage ui:live
```

`mage dev` and `mage ui:check` build with the tag `devsignin` and start the site
with `-dev-sign-in`. Then
`http://localhost:8080/dev/sign-in?as=user|other|admin|roles&next=/account`
signs a test person in (a normal user, a second user, an admin, a user with
roles). It answers only GET on a loopback host. The production binary and the
image are built without the tag, so they have no flag and no code of
it, and the route is never registered. The flag refuses to start on Cloud Run,
with `FEEDBACK_INBOX_URL` set, or with the mounted secrets file.

Use a `Host` header to preview the Amasser page locally:

```bash
curl -H "Host: amasser.keyforge.cards" http://localhost:8080/
```

## Source code of the sites

This repository is the landing site. Each other site has its own repository,
and each of them links back here.

- [learn.keyforge.cards](https://learn.keyforge.cards):
  [keyforge-learn](https://github.com/dmikalova/keyforge-learn)
- [codex.keyforge.cards](https://codex.keyforge.cards):
  [keyforge-codex](https://github.com/dmikalova/keyforge-codex)
- [decks.keyforge.cards](https://decks.keyforge.cards):
  [keyforge-decks](https://github.com/dmikalova/keyforge-decks)
- [gallery.keyforge.cards](https://gallery.keyforge.cards):
  [keyforge-gallery](https://github.com/dmikalova/keyforge-gallery)
- [amasser.keyforge.cards](https://amasser.keyforge.cards):
  [keyforge-amasser](https://github.com/dmikalova/keyforge-amasser)
- [keyfordle.keyforge.cards](https://keyfordle.keyforge.cards):
  [keyforge-wordle](https://github.com/dmikalova/keyforge-wordle)
- [chains.keyforge.cards](https://chains.keyforge.cards):
  [keyforge-chains](https://github.com/dmikalova/keyforge-chains)
- [bingo.keyforge.cards](https://bingo.keyforge.cards):
  [keyforge-bingo](https://github.com/dmikalova/keyforge-bingo)
- [login.keyforge.cards](https://login.keyforge.cards):
  [login](https://github.com/dmikalova/login)
- The Discord bot: [discord-bots](https://github.com/dmikalova/discord-bots)
- The card data and art: [keyforge-data](https://github.com/dmikalova/keyforge-data)
- The shared KeyForge frame and themes:
  [keyforge-ui](https://github.com/dmikalova/keyforge-ui)

## Frame and themes

Both pages use the page frame of
[mklv-ui](https://github.com/dmikalova/mklv-ui) `layout`, with the KeyForge
settings of [keyforge-ui](https://github.com/dmikalova/keyforge-ui).
`kfui.NewSite` gives each page these parts:

- The sticky header: the key mark, the KeyForge logo, the page name and the
  menu.
- The About, Theme and Help dialogs. About has the Ghost Galaxy disclaimer, a link to /credits
  and the source link of the app. The source link of the Amasser page is the
  keyforge-amasser repository.
- The house themes, in dark and light. The default mode is System.
- The 404 page.

The house themes, their samples and `mage theme:sample` are in keyforge-ui.
This repository has no theme files. The reader's theme and mode are in the
`kf-theme` and `kf-theme-mode` cookies on `keyforge.cards`, so every
keyforge.cards site reads them.

The old URLs `/theme/theme.css`, `/theme/theme.js` and `/favicon.svg` serve
the files of the current theme bundle.

## Landing page

The landing page lists the apps of the keyforge-ui registry in its groups:
Learn, KeyForge Tools and KeyForge Mini Games. Learn leads the page: on a wide
screen its tiles are large rows, and more tiles share the row as they come.
Each app has a square tile and its one-line description. The tile follows the
theme and the mode of the reader: the background, the glow and the title
(`App.PreviewTitle`) use the theme roles, and the picture of keyforge-ui
(`App.TileFile`) lies over them with its alpha WebP (`App.TileMaskFile`) as
the CSS mask. The tiles of the first group load at once, and the others
lazily. `/og.webp` and the `og:image` URL serve the link
preview of the app from keyforge-ui. Change the images in keyforge-ui with
`mage previews`.
