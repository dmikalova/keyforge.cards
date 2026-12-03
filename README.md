# keyforge.cards

The landing pages for keyforge.cards and its subdomains.

## Sites

One Cloud Run service serves two sites. It picks the site from the request
host:

- **keyforge.cards**: the index of the KeyForge tools, with a theme picker.
- **amasser.keyforge.cards**: the page of the Amasser browser extension.

Any other host gets the keyforge.cards page.

## Routes

| Route              | Purpose                                              |
| ------------------ | ---------------------------------------------------- |
| `/`                | The page of the host's site                          |
| `/og.jpg`          | The link preview image of the host's site            |
| `/favicon.svg`     | The shared favicon                                   |
| `/theme/theme.css` | The shared themes, at the URL from before the Go app |
| `/theme/theme.js`  | The shared theme script, at the same kind of URL     |
| `/static/`         | The versioned static files that the pages load       |
| `/robots.txt`      | The crawler policy: search engines yes, AI no        |
| `/sitemap.xml`     | The sitemap of the host's site                       |
| `/health`          | The health check                                     |

## Development

The site is Go and [templ](https://templ.guide). It needs Go and
[mage](https://magefile.org).

```bash
# Run the site on port 8080
go run ./cmd/keyforge-cards

# Write the Go code of the .templ files again (commit the result)
mage templ

# Format, then run every check
mage ci:fix && mage ci:check

# Check both sites in headless Chrome, locally and live
mage ui:check
mage ui:live
```

Use a `Host` header to preview the Amasser page locally:

```bash
curl -H "Host: amasser.keyforge.cards" http://localhost:8080/
```

## Themes

A reader can pick a theme: the default theme or one of the KeyForge houses.
The choice is kept in the `kf-theme` cookie on `keyforge.cards`, so every
keyforge.cards site can read it. The themes come from
[mklv-ui](https://github.com/dmikalova/mklv-ui). It makes Material color
schemes and checks each text and border pair against the WCAG 2 contrast
minimums.

- `theme/themes.json` is the source.
- `internal/web/static/css/theme.css` and `internal/web/static/js/theme.js`
  are generated.

Edit `theme/themes.json`, then write the files again:

```bash
mage theme:build
```

See every theme side by side, with the card that each house theme comes
from:

```bash
mage theme:preview
```

### House colors

Each house's colors come from the frame of its action cards:

| Theme color | Card area                             | Method   |
| ----------- | ------------------------------------- | -------- |
| Seed        | The title banner                      | `vivid`  |
| Secondary   | The card type band, right of the text | `vivid`  |
| Tertiary    | The text box background               | `common` |

`theme/samples.json` lists five action cards for each house, from different
sets where the house has them. Martian Civil War cards are not in the list:
their frames are different. It also gives each area as a box, in fractions
of the card size.

For each area, mklv-ui reads one color per card, then keeps the color
nearest to the other cards' colors. So a card with an odd frame does not
change the result. Sample the colors again, for example after a change to
the card list:

```bash
mage theme:sample
```

The task writes the colors and the first card's image URL into
`theme/themes.json`, then builds the theme files. Ironyx Rebels and Elders
are Martian Civil War factions, so they have no theme.

The default theme keeps the site's amber seed (`#f5a623`) and its purple
neutral (`#2b1d33`).

### Favicon

`theme/favicon.svg` is the MKLV key, as a template with role placeholders.
`mage theme:build` writes one favicon for each theme and mode to
`internal/web/static/img/favicon/`, and the default theme's one to
`internal/web/static/img/favicon.svg`. The theme script points the page's
icon at the reader's theme and mode. Every keyforge.cards site has a copy of
the template: change them together.

### Light mode

`theme/themes.json` builds a dark and a light mode. Dark is the default. The
pages have no mode picker yet, so every reader gets dark. To show light mode,
add a picker to a page:

```html
<label>Mode <select data-mode-picker></select></label>
```
