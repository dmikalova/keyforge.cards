# Todo

The open work for keyforge.cards and amasser.keyforge.cards. The done work is
in the git history. The plan for all the KeyForge sites is in Notion
("keyforge.cards — shared UI and login").

## Landing page

- Group the app links: Learn; Tools (Decks, Cards, Amasser); Mini games
  (KeyFordle, Chains, Bingo).
- Show a square preview image for each app, from the shared preview
  generator in keyforge-ui.
- Use the shared header, with the page name "keyforge.cards". Remove the
  footer.

## Amasser page

- Use the shared header, with the page name "Amasser". Remove the footer.
- Add the Ghost Galaxy notice to the About dialog. The page has no notice
  now.

## Shared UI

- Move the house themes, `theme/samples.json`, and `mage theme:sample` to
  keyforge-ui. Then delete the local theme files and `theme/`.
- Use the mklv-ui packages in place of the local copies: `static`, `robots`,
  `ratelimit`, and `icons`.
- Keep the old `/theme/theme.css`, `/theme/theme.js`, `/og.jpg`, and
  `/favicon.svg` URLs, or send them to the new ones. Other sites and link
  previews point at them.
