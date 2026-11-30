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
mage theme
```

### House seeds

Each house's seed and accent come from its full-color house symbol:

```bash
go run github.com/dmikalova/mklv-ui/cmd/mklv-theme@latest seeds <symbol>
```

The `pick` line of the output gives the seed and the accent. The symbols are
in keyforge-bingo (`internal/web/static/img/bg/<house>.webp`). The Ouboros and
Ironyx Rebels symbols are in keyforge-data (`assets/icons/house/<house>.png`).
The default theme keeps the site's amber seed (`#f5a623`) and its purple
neutral (`#2b1d33`).
