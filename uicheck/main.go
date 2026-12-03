// Command uicheck loads the keyforge.cards pages in headless Chrome at a desk
// width and a phone width. It checks what the Go tests do not reach: the
// pages render with no console errors, every stylesheet loads, the phone
// layout has no horizontal scroll, and the theme picker changes the theme
// and keeps it after a reload. Run it with `mage ui:check` for a local
// build, or `mage ui:live` for the deployed sites.
//
// It is its own module, so the site's module does not depend on chromedp.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/cdproto/log"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// timeout bounds the checks of one page at one width.
const timeout = 30 * time.Second

func main() {
	keyforge := flag.String("keyforge", "https://keyforge.cards", "the URL of the landing page")
	amasser := flag.String(
		"amasser",
		"https://amasser.keyforge.cards",
		"the URL of the Amasser page",
	)
	local := flag.Bool("local", false, "map the keyforge.cards hosts to 127.0.0.1")
	out := flag.String("out", "tmp/ui", "the directory for the screenshots")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o750); err != nil {
		fmt.Println("ERROR", err)
		os.Exit(1)
	}

	failed := false

	for _, w := range []width{{"wide", 1280, 900, false}, {"narrow", 390, 844, true}} {
		c := &checker{out: *out, local: *local, w: w}
		c.landing(strings.TrimSuffix(*keyforge, "/") + "/")
		c.amasser(strings.TrimSuffix(*amasser, "/") + "/")

		if c.failed {
			failed = true
		}
	}

	if failed {
		fmt.Println("FAILED")
		os.Exit(1)
	}

	fmt.Println("ALL UI CHECKS PASS")
}

// width is one screen size.
type width struct {
	name   string
	w, h   int64
	mobile bool
}

// checker runs the checks at one width.
type checker struct {
	out    string
	local  bool
	w      width
	failed bool
}

func (c *checker) check(ok bool, what string, got any) {
	status := "PASS"
	if !ok {
		status = "FAIL"
		c.failed = true
	}

	fmt.Printf("%s %s %s: %v\n", status, c.w.name, what, got)
}

// browser starts a Chrome tab and collects its console errors.
func (c *checker) browser() (context.Context, func(), *[]string) {
	opts := chromedp.DefaultExecAllocatorOptions[:]
	if c.local {
		opts = append(opts, chromedp.Flag(
			"host-resolver-rules",
			"MAP keyforge.cards 127.0.0.1, MAP amasser.keyforge.cards 127.0.0.1",
		))
	}

	actx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancelTab := chromedp.NewContext(actx)
	ctx, cancelTime := context.WithTimeout(ctx, timeout)

	errs := &[]string{}

	chromedp.ListenTarget(ctx, func(ev any) {
		switch e := ev.(type) {
		case *runtime.EventExceptionThrown:
			*errs = append(*errs, "exception: "+e.ExceptionDetails.Text)
		case *runtime.EventConsoleAPICalled:
			if e.Type == runtime.APITypeError {
				*errs = append(*errs, "console.error")
			}
		case *log.EventEntryAdded:
			if e.Entry.Level == log.LevelError {
				*errs = append(*errs, "log: "+e.Entry.Text+" "+e.Entry.URL)
			}
		}
	})

	return ctx, func() { cancelTime(); cancelTab(); cancelAlloc() }, errs
}

// load opens the URL at the checker's width.
func (c *checker) load(ctx context.Context, u string) error {
	return chromedp.Run(ctx,
		log.Enable(),
		chromedp.EmulateViewport(c.w.w, c.w.h, chromedp.EmulateMobile),
		chromedp.Navigate(u),
		chromedp.WaitVisible("h1.logo", chromedp.ByQuery),
	)
}

// common runs the checks that every page gets, then saves a screenshot.
func (c *checker) common(ctx context.Context, page string, errs *[]string) {
	var sheets int

	var broken []string

	var overflow bool

	err := chromedp.Run(ctx,
		chromedp.Evaluate(`document.styleSheets.length`, &sheets),
		// A stylesheet that failed to load has no rules.
		chromedp.Evaluate(`[...document.styleSheets]
			.filter(s => { try { return s.cssRules.length === 0 } catch { return true } })
			.map(s => s.href)`, &broken),
		chromedp.Evaluate(
			`document.documentElement.scrollWidth > window.innerWidth`, &overflow),
	)
	c.check(err == nil && sheets > 0 && len(broken) == 0, page+" stylesheets load",
		fmt.Sprintf("%d sheets, broken %v, err %v", sheets, broken, err))

	if c.w.mobile {
		c.check(!overflow, page+" no horizontal scroll", overflow)
	}

	var shot []byte
	if err := chromedp.Run(ctx, chromedp.FullScreenshot(&shot, 90)); err == nil {
		name := filepath.Join(c.out, page+"-"+c.w.name+".png")
		err = os.WriteFile(name, shot, 0o600)
		c.check(err == nil, page+" screenshot", name)
	}

	c.check(len(*errs) == 0, page+" no console errors", *errs)
}

func (c *checker) landing(u string) {
	ctx, cancel, errs := c.browser()
	defer cancel()

	if err := c.load(ctx, u); err != nil {
		c.check(false, "landing loads", err)

		return
	}

	var logo string

	var links, themes int

	var pickerShown bool

	err := chromedp.Run(
		ctx,
		chromedp.Text("h1.logo", &logo, chromedp.ByQuery),
		chromedp.Evaluate(`document.querySelectorAll("a.app-link").length`, &links),
		chromedp.Evaluate(
			`document.querySelector("select[data-theme-picker]").options.length`,
			&themes,
		),
		chromedp.Evaluate(
			`getComputedStyle(document.querySelector(".theme-picker")).display !== "none"`,
			&pickerShown,
		),
	)
	c.check(err == nil && logo == "keyforge.cards", "landing has the logo", logo)
	c.check(links == 7, "landing has 7 app links", links)
	c.check(themes > 1 && pickerShown, "landing theme picker is filled and shown", themes)

	// Picking a theme sets it on the page and in the cookie, and a reload
	// keeps it.
	var before, after, theme, kept, picked string

	err = chromedp.Run(ctx,
		chromedp.Evaluate(`getComputedStyle(document.body).backgroundColor`, &before),
		chromedp.SetValue("select[data-theme-picker]", "brobnar", chromedp.ByQuery),
		chromedp.Evaluate(`document.querySelector("select[data-theme-picker]")
			.dispatchEvent(new Event("change")); document.documentElement.dataset.theme`, &theme),
		chromedp.Evaluate(`getComputedStyle(document.body).backgroundColor`, &after),
		chromedp.Reload(),
		chromedp.WaitVisible("h1.logo", chromedp.ByQuery),
		chromedp.Evaluate(`document.documentElement.dataset.theme`, &kept),
		chromedp.Evaluate(`document.querySelector("select[data-theme-picker]").value`, &picked),
	)
	c.check(err == nil && theme == "brobnar" && before != after,
		"landing picker changes the theme", before+" -> "+after)
	c.check(kept == "brobnar" && picked == "brobnar", "landing theme survives a reload", kept)

	// The page starts in dark mode. The light mode is built but has no
	// picker yet, so the check sets it through the script's API.
	var startMode, dark, light, keptMode, icon string

	err = chromedp.Run(ctx,
		chromedp.Evaluate(`document.documentElement.dataset.mode`, &startMode),
		chromedp.Evaluate(`getComputedStyle(document.body).backgroundColor`, &dark),
		chromedp.Evaluate(`mklvTheme.setMode("light")`, nil),
		chromedp.Evaluate(`getComputedStyle(document.body).backgroundColor`, &light),
		chromedp.Reload(),
		chromedp.WaitVisible("h1.logo", chromedp.ByQuery),
		chromedp.Evaluate(`document.documentElement.dataset.mode`, &keptMode),
		chromedp.Evaluate(
			`document.querySelector('link[rel~="icon"]').getAttribute("href")`,
			&icon,
		),
	)
	c.check(err == nil && startMode == "dark" && dark != light,
		"landing light mode changes the colors", dark+" -> "+light)
	c.check(keptMode == "light", "landing mode survives a reload", keptMode)
	c.check(icon == "/static/img/favicon/brobnar-light.svg",
		"landing favicon follows the theme and mode", icon)

	c.common(ctx, "landing", errs)
}

func (c *checker) amasser(u string) {
	ctx, cancel, errs := c.browser()
	defer cancel()

	if err := c.load(ctx, u); err != nil {
		c.check(false, "amasser loads", err)

		return
	}

	var logo string

	var buttons, features, themes int

	var pickerShown bool

	err := chromedp.Run(ctx,
		chromedp.Text("h1.logo", &logo, chromedp.ByQuery),
		chromedp.Evaluate(`document.querySelectorAll("a.button").length`, &buttons),
		chromedp.Evaluate(`document.querySelectorAll(".features li").length`, &features),
		chromedp.Evaluate(
			`document.querySelector("select[data-theme-picker]").options.length`,
			&themes,
		),
		chromedp.Evaluate(
			`getComputedStyle(document.querySelector(".theme-picker")).display !== "none"`,
			&pickerShown,
		),
	)
	c.check(err == nil && logo == "Amasser", "amasser has the logo", logo)
	c.check(buttons == 3 && features == 4, "amasser has its buttons and features",
		fmt.Sprintf("%d buttons, %d features", buttons, features))
	c.check(themes > 1 && pickerShown, "amasser theme picker is filled and shown", themes)

	c.common(ctx, "amasser", errs)
}
