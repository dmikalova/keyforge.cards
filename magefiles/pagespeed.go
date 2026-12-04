//go:build mage

package main

import (
	"context"

	"github.com/dmikalova/project-standards/pagespeed"
)

// pageList is the file of the pages that PageSpeed scores.
const pageList = "docs/pagespeed-pages.txt"

// PageSpeed scores every page in docs/pagespeed-pages.txt on mobile and
// desktop with PageSpeed Insights: the home page of each keyforge.cards site,
// and a detail page and a page with a query. It prints the audits that lose
// points, then a summary table. It fails when an audit fails that the list
// does not ignore. The full reports are in the system temporary directory, under
// pagespeed/. The weekly PageSpeed workflow runs it.
func PageSpeed(ctx context.Context) error {
	return pagespeed.Pages(ctx, pageList)
}
