# Context

The vocabulary of this repository.

## Site

One of the two pages that the service serves: the landing page at
keyforge.cards, or the Amasser page at amasser.keyforge.cards. The request
host picks the site. Each site has its own frame from `kfui.NewSite`.

## Landing page

The keyforge.cards index of the KeyForge sites, in the groups of the
keyforge-ui app registry: Learn, KeyForge Tools and KeyForge Mini Games.

## Preview

The square image of an app on the landing page (600×600), and the link
preview image of a host (1200×630). keyforge-ui makes them with the mklv-ui
preview generator and embeds them.

## Theme

A color scheme: the default theme or a KeyForge house, in dark or light
mode. Every keyforge.cards site reads the theme from the `kf-theme` cookie
and the mode from the `kf-theme-mode` cookie.
