# Context

The vocabulary of this repository.

## Site

One of the two pages that the service serves: the landing page at
keyforge.cards, or the Amasser page at amasser.keyforge.cards. The request
host picks the site. Each site has its own frame from `kfui.NewSite`.

## Landing page

The keyforge.cards index of the KeyForge sites, in the groups of the
keyforge-ui app registry: Learn, Tools and Mini games.

## Preview

The square image of an app on the landing page. Today it is a placeholder
in the theme colors: the key mark and the motif icon of the app.

## Theme

A color scheme: the default theme or a KeyForge house, in dark or light
mode. Every keyforge.cards site reads the theme from the `kf-theme` cookie
and the mode from the `kf-theme-mode` cookie.
