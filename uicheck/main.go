// Command uicheck loads the keyforge.cards pages in headless Chrome at a desk
// width and a phone width. It checks what the Go tests do not reach: the
// pages render their content with no console errors, every stylesheet
// loads, the phone layout has no horizontal scroll, and the mklv-ui page
// frame works: the header, the menu, the dialogs, the themes and the modes.
// It also checks the old URLs that other sites use. Run it with
// `mage ui:check` for a local build, or `mage ui:live` for the deployed
// sites.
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

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/log"
	"github.com/chromedp/cdproto/network"
	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// timeout bounds the checks of one page at one width.
const timeout = 4 * time.Minute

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

	for _, w := range []width{{"wide", 1280, 900, false}, {"narrow", 360, 800, true}} {
		for _, p := range []page{
			{
				name: "landing", url: strings.TrimSuffix(*keyforge, "/") + "/",
				title: "KF Cards", source: "https://github.com/dmikalova/keyforge.cards",
				content: landingContent,
				legal:   true,
			},
			{
				name: "amasser", url: strings.TrimSuffix(*amasser, "/") + "/",
				title: "Amasser", source: "https://github.com/dmikalova/keyforge-amasser",
				content: amasserContent,
			},
		} {
			c := &checker{out: *out, local: *local, w: w, p: p}
			if *local {
				c.guard = newLiveGuard([]string{*keyforge, *amasser}, localStubs())
			}

			c.run()

			if c.failed {
				failed = true
			}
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

// page is one of the two pages.
type page struct {
	name string
	url  string
	// title is the page name in the header.
	title string
	// source is the source link of the About dialog.
	source string
	// content checks the content of the page.
	content func(c *checker)
	// legal tells that the host serves the privacy policy and the terms of
	// use.
	legal bool
}

// checker runs the checks of one page at one width.
type checker struct {
	ctx  context.Context
	errs *[]string
	// asks are the requests of the page to the account API of login.
	asks   *[]string
	out    string
	local  bool
	guard  *liveGuard
	w      width
	p      page
	failed bool
	// script is the fake extension of withScript.
	script cdppage.ScriptIdentifier
}

func (c *checker) expect(what string, ok bool, got any) {
	status := "PASS"
	if !ok {
		status = "FAIL"
		c.failed = true
	}

	fmt.Printf("%s %s %s %s: %v\n", status, c.w.name, c.p.name, what, got)
}

// eval runs a script that returns a string, or a promise of one.
func (c *checker) eval(js string) string {
	var s string

	await := func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }
	if err := chromedp.Run(c.ctx, chromedp.Evaluate(js, &s, await)); err != nil {
		return "error: " + err.Error()
	}

	return s
}

func (c *checker) wait(d time.Duration) { _ = chromedp.Run(c.ctx, chromedp.Sleep(d)) }

// open loads a path of the page's host and waits for the header.
func (c *checker) open(path string) bool {
	err := chromedp.Run(c.ctx,
		chromedp.Navigate(strings.TrimSuffix(c.p.url, "/")+path),
		chromedp.WaitVisible("#mk-header", chromedp.ByQuery),
	)
	if err != nil {
		c.expect("loads "+path, false, err)

		return false
	}

	return true
}

// shot saves a full-page screenshot.
func (c *checker) shot(name string) {
	var b []byte
	if err := chromedp.Run(c.ctx, chromedp.FullScreenshot(&b, 90)); err != nil {
		c.expect("screenshot "+name, false, err)

		return
	}

	file := filepath.Join(c.out, c.p.name+"-"+name+"-"+c.w.name+".png")
	err := os.WriteFile(file, b, 0o600)
	c.expect("screenshot "+name, err == nil, file)
}

// scheme sets the system color scheme of the browser: "dark" or "light".
func (c *checker) scheme(mode string) {
	_ = chromedp.Run(c.ctx, emulation.SetEmulatedMedia().WithFeatures(
		[]*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: mode}},
	))
}

// clearCookies removes the theme cookies, so the page has the defaults.
func (c *checker) clearCookies() { _ = chromedp.Run(c.ctx, network.ClearBrowserCookies()) }

// key sends a key press to the page.
func (c *checker) key(k string) {
	c.eval(`(() => { document.body.dispatchEvent(new KeyboardEvent('keydown', {key: '` + k +
		`', bubbles: true})); return '' })()`)
	c.wait(300 * time.Millisecond)
}

// browser starts a Chrome tab and collects its console errors.
func (c *checker) browser() func() {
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
	asks := &[]string{}

	chromedp.ListenTarget(ctx, func(ev any) {
		switch e := ev.(type) {
		case *runtime.EventExceptionThrown:
			text := e.ExceptionDetails.Text
			if x := e.ExceptionDetails.Exception; x != nil {
				text += " " + x.Description
			}

			*errs = append(*errs, "exception: "+text)
		case *runtime.EventConsoleAPICalled:
			if e.Type == runtime.APITypeError {
				*errs = append(*errs, "console.error")
			}
		case *network.EventRequestWillBeSent:
			if strings.HasPrefix(e.Request.URL, meURL) {
				*asks = append(*asks, e.Request.Method+" "+e.Request.URL)
			}
		case *log.EventEntryAdded:
			// The 404 check loads a missing page on purpose, and so does the check of a scanner script that is missing.
			if e.Entry.Level == log.LevelError && !strings.Contains(e.Entry.URL, "/no-such-page") &&
				!strings.Contains(e.Entry.URL+e.Entry.Text, "/vendor/missing.js") {
				*errs = append(*errs, "log: "+e.Entry.Text+" "+e.Entry.URL)
			}
		}
	})

	c.ctx, c.errs, c.asks = ctx, errs, asks

	return func() { cancelTime(); cancelTab(); cancelAlloc() }
}

func (c *checker) run() {
	defer c.browser()()

	err := chromedp.Run(c.ctx,
		log.Enable(),
		network.Enable(),
		chromedp.EmulateViewport(c.w.w, c.w.h, func(p *emulation.SetDeviceMetricsOverrideParams,
			t *emulation.SetTouchEmulationEnabledParams,
		) {
			if c.w.mobile {
				chromedp.EmulateMobile(p, t)
			}
		}),
	)
	if err != nil {
		c.expect("starts", false, err)

		return
	}

	if c.guard != nil {
		if err := c.guard.start(c.ctx); err != nil {
			c.expect("starts", false, err)

			return
		}
	}

	c.scheme("dark")
	c.clearCookies()

	if !c.open("/") {
		return
	}

	c.p.content(c)
	c.header()
	c.common()
	c.menu()
	c.about()
	c.themeDialog()
	c.modes()
	c.oldURLs()
	c.notFound()

	if c.p.legal {
		c.legalPages()
		c.accountPage()
	}

	// The check clears the cookies, so the reader has no sign-in hint.
	c.expect("no request to /api/me while signed out", len(*c.asks) == 0, *c.asks)
	c.expect("no console errors", len(*c.errs) == 0, *c.errs)

	if c.guard != nil {
		hits := c.guard.blocked()
		c.expect("no request to a live "+liveDomain+" host", len(hits) == 0, hits)
	}
}

// landingContent checks the groups, the apps and the square previews.
func landingContent(c *checker) {
	got := c.eval(`(() => {
		// The Admin link stays hidden from a reader without the admin role.
		const shown = '.group:not([hidden]) ';
		const groups = [...document.querySelectorAll(shown + 'h2')].map(h => h.textContent).join('|');
		const apps = [...document.querySelectorAll(shown + 'a.app .app-text .mk-sr')].map(e => e.textContent).join('|');
		const descs = [...document.querySelectorAll(shown + 'a.app .app-desc')].filter(e => e.textContent.length > 10).length;
		const community = document.querySelectorAll(shown + '.community li:not([hidden]) a.community-link').length;
		const local = document.querySelector('.group-learn .group-more a') ? 1 : 0;
		const more = [...document.querySelectorAll('.group-more-tools li')].map(li => (li.hidden ? '-' : '+') + li.querySelector('.app-name').textContent).join(' ');
		return groups + ' / ' + apps + ' / ' + descs + ' / ' + community + ' ' + local + ' / ' + more;
	})()`)
	c.expect(
		"has the groups, the apps with Local groups, their lines and the community links",
		got == "Play KeyForge|KeyForge Tools|KeyForge Mini Games|Community resources|More tools / Learn|Codex|Local groups|Decks|Gallery|Amasser|KeyFordle|Chains|Bingo / 9 / 18 0 / +Discord Bot -Admin +Privacy +Terms +Credits +Source",
		got,
	)

	square := c.eval(`(() => {
		const ps = [...document.querySelectorAll('a.app .preview')];
		const tile = img => img && (img.src.includes('/static/kfui/previews/') || /\/og\/tile\.webp(\?s=\d+&v=\d+)?$/.test(img.src)) && img.alt === '' && /-mask\.webp|\/og\/mask\.webp/.test(getComputedStyle(img).maskImage);
		const deck = img => img && /^https:\/\/decks\.keyforge\.cards\/random\/decklist\.webp\?s=\d+$/.test(img.src) && img.alt === '' && getComputedStyle(img).maskImage === 'none';
		const map = img => img && img.src.startsWith('https://storage.googleapis.com/') && /\/images\/art\/map\/kf-map(\.[0-9a-f]{10})?\.webp$/.test(img.src) && img.alt === '' && getComputedStyle(img).maskImage === 'none';
		const fan = p => { const cs = [...p.querySelectorAll('.fan img.fan-card')]; return cs.length === 5 && cs.every(i => i.src.startsWith('https://storage.googleapis.com/') && i.alt === '') };
		const bad = ps.filter(p => { const r = p.getBoundingClientRect(); const t = p.querySelector('.preview-title'); return !t || r.width < 100 || Math.abs(r.width - r.height) > 1 || !(tile(p.querySelector('img.preview-art')) || deck(p.querySelector('img.preview-art')) || map(p.querySelector('img.preview-art')) || fan(p)) || getComputedStyle(p).overflow !== 'visible' || t.textContent.trim() === '' || t.getBoundingClientRect().width > r.width });
		const first = ps[0] && ps[0].querySelector('img'); const loaded = first && first.complete && first.naturalWidth === 600 ? 0 : 1;
		return ps.length + ' ' + (bad.length + loaded);
	})()`)
	c.expect(
		"each app has a square tile that does not clip, and the first one loaded",
		square == "9 0",
		square,
	)

	seeds := c.eval(`(() => {
		const seed = u => (u.match(/\/og\/(?:tile|mask)\.webp\?s=(\d+)&v=\d+/) || [])[1] || '';
		return [...document.querySelectorAll('a.app[data-app="decks"] img.preview-art, a.app[data-app="gallery"] .preview')]
			.map(e => { if (e.classList.contains('preview-fan')) return 'ok'; if (e.classList.contains('preview-deck')) return /\/random\/decklist\.webp\?s=\d+$/.test(e.src) && getComputedStyle(e).maskImage === 'none' ? 'ok' : e.src; const i = e.matches('img') ? e : e.querySelector('img.preview-art'); if (!i) return 'no tile'; const s = seed(i.src); return s !== '' && s === seed(getComputedStyle(i).maskImage) ? 'ok' : i.src }).join(' ');
	})()`)
	c.expect(
		"Decks is a random deck list image without a mask, and Cards is a fan or a random tile with one seed",
		seeds == "ok ok",
		seeds,
	)

	// The deck list image of the Decks tile loads, lies in its square, and
	// has round corners of about 1 % of its width, so the corners do not
	// cut the QR code at the top right.
	deck := c.eval(`(() => {
		const i = document.querySelector('a.app[data-app="decks"] img.preview-deck');
		if (!i) return 'no image';
		i.scrollIntoView({block: 'center'});
		return new Promise(res => { const done = () => { const r = i.getBoundingClientRect(), p = i.parentElement.getBoundingClientRect(); const rad = parseFloat(getComputedStyle(i).borderTopRightRadius);
			if (!i.complete || i.naturalWidth !== 1200) return res('not loaded ' + i.naturalWidth);
			if (r.left < p.left - 1 || r.right > p.right + 1 || r.top < p.top - 1 || r.bottom > p.bottom + 1) return res('out of the tile');
			res(rad > 0 && rad <= r.width * 0.012 ? 'ok' : 'radius ' + rad + ' of ' + r.width); };
			if (i.complete) done(); else { i.addEventListener('load', done); i.addEventListener('error', done); } });
	})()`)
	c.expect("the Decks image loads in its square with a small corner radius", deck == "ok", deck)

	// Each community link has the icon of its site, loaded, in a squircle.
	icons := c.eval(`(() => {
		// A lazy icon of the hidden Admin link never loads.
		const ls = [...document.querySelectorAll('.group:not([hidden]) .community li:not([hidden]) a.community-link')];
		ls.at(-1)?.scrollIntoView({block: 'center'});
		return Promise.all(ls.map(l => new Promise(res => { const i = l.querySelector('img.site-icon'); if (!i) return res(l.textContent.trim() + ': no icon');
			const done = () => { const r = i.getBoundingClientRect(); res(i.naturalWidth > 0 && Math.abs(r.width - r.height) < 1 && r.width >= 32 && getComputedStyle(i).borderRadius === '28%' ? 'ok' : i.src + ': ' + i.naturalWidth + ' ' + r.width); };
			if (i.complete) done(); else { i.addEventListener('load', done); i.addEventListener('error', done); } }))).then(a => a.filter(s => s !== 'ok').join(' | ') || 'ok ' + a.length);
	})()`)
	c.expect(
		"each community link and the Discord Bot link has its icon in a squircle",
		icons == "ok 18",
		icons,
	)

	// Each community description fits in two lines.
	lines := c.eval(
		`(() => [...document.querySelectorAll('.group:not([hidden]) .community li:not([hidden]) .app-desc')]
		.filter(d => d.scrollHeight > d.clientHeight + 1)
		.map(d => d.textContent).join(' | ') || 'ok')()`,
	)
	c.expect("each community description fits in two lines", lines == "ok", lines)

	// At rest the fan of the Cards tile is in the square. The tile has a
	// fan if the gallery serves the card pool.
	fan := c.eval(`(() => {
		const p = document.querySelector('a.app[data-app="gallery"] .preview-fan');
		if (!p) return 'no fan';
		const r = p.getBoundingClientRect();
		const out = [...p.querySelectorAll('img.fan-card')].filter(i => { const b = i.getBoundingClientRect(); return b.left < r.left - 1 || b.right > r.right + 1 || b.top < r.top - 1 || b.bottom > r.bottom + 1 }).length;
		return out === 0 ? 'ok' : out + ' cards out of the tile';
	})()`)
	c.expect(
		"the fan of the Cards tile is in its square at rest",
		fan == "ok" || fan == "no fan",
		fan,
	)

	tap := c.eval(
		`(() => { const h = Math.min(...[...document.querySelectorAll('a.app')].map(a => a.getBoundingClientRect().height)); return h >= 44 ? 'ok' : String(h) })()`,
	)
	c.expect("the app links are 44px tall or more", tap == "ok", tap)

	h1 := c.eval(`document.querySelector('main h1')?.textContent || ''`)
	c.expect("has the h1", strings.Contains(h1, "KeyForge"), h1)
}

// amasserContent checks the store buttons, the source link and the
// features.
func amasserContent(c *checker) {
	got := c.eval(`(() => {
		const b = [...document.querySelectorAll('.buttons a.button:not([hidden])')].map(a => a.textContent.trim()).join('|');
		const src = document.querySelector('.buttons a.secondary')?.href;
		const f = document.querySelectorAll('.features li').length;
		return b + ' ' + src + ' ' + f;
	})()`)
	c.expect("has the store buttons, the source link and the features", got ==
		"Chrome Web Store|Firefox Add-ons|Source on GitHub https://github.com/dmikalova/keyforge-amasser 5", got)

	c.amasserSettings()
}

// fakeAmasserV1 marks the page as Amasser 1 does. Amasser 1 has no sync page.
const fakeAmasserV1 = `(() => {
	const mark = () => document.documentElement && (document.documentElement.dataset.amasser = '1.4.0');
	if (!mark()) new MutationObserver((_, o) => { if (mark()) o.disconnect(); }).observe(document, {childList: true});
})()`

// withScript runs src in each new document until dropScript.
func (c *checker) withScript(src string) bool {
	err := chromedp.Run(c.ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		c.script, err = cdppage.AddScriptToEvaluateOnNewDocument(src).Do(ctx)

		return err
	}))
	if err != nil {
		c.expect("adds the fake extension", false, err)

		return false
	}

	return true
}

// expectSelectLook checks the computed style of a select of mklv-ui: the
// arrow is there (two gradients, no native look) and the room for it is in
// the padding at the end, not the start. A site rule that sets padding or
// background on the select would show here.
func (c *checker) expectSelectLook(what, selector string) {
	got := c.eval(`(() => {
		const s = document.querySelector('` + selector + `');
		if (!s) return 'no select';
		const c = getComputedStyle(s), px = (v) => parseFloat(v);
		return [s.classList.contains('mk-select'), c.appearance, px(c.paddingInlineEnd) >= 32, px(c.paddingInlineEnd) > px(c.paddingInlineStart) + 12,
			(c.backgroundImage.match(/linear-gradient/g) || []).length, px(c.minHeight) >= 36 || s.getBoundingClientRect().height >= 36].join(' | ');
	})()`)
	c.expect(
		what+" has the padding and the arrow of mk-select",
		got == "true | none | true | true | 2 | true",
		got,
	)
}

// dropScript removes the script of withScript.
func (c *checker) dropScript() {
	_ = chromedp.Run(c.ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		return cdppage.RemoveScriptToEvaluateOnNewDocument(c.script).Do(ctx)
	}))
}

// fakeAmasser is a bridge that answers as the Amasser extension does, with
// two Master Vault accounts, a Decks of KeyForge account that must sign in
// again, and a keyforge.cards account.
const fakeAmasser = `(() => {
	// The script runs before the html element exists.
	const mark = () => document.documentElement && (document.documentElement.dataset.amasser = '2.0.0');
	if (!mark()) new MutationObserver((_, o) => { if (mark()) o.disconnect(); }).observe(document, {childList: true});
	const st = {
		version: '2.3.0',
		build: '',
		settings: {targets: {dok: true, tco: false, kfc: true}, auto: true, links: {dok: true, kfc: false},
			remove: {dok: false, tco: false, kfc: false}, notes: {sync: true, winner: 'kfc'}, reports: true, mapping: {}, updatedAt: 1},
		accounts: [
			{site: 'mv', id: 'm1', username: 'ada', signedOut: false, synced: 1200},
			{site: 'mv', id: 'm2', username: 'bob', signedOut: false, synced: 34},
			{site: 'dok', id: 'd1', username: 'ada-dok', signedOut: true, synced: 1200, expected: 1234},
			{site: 'kfc', id: 'k1', username: 'ada', signedOut: false, synced: 1234, expected: 1234},
		],
		status: {state: 'idle', stage: '', started: 0, heartbeat: 0, finished: 1765500000000, error: '', decks: 1234, account: ''},
		log: [{at: 1765500000000, run: 1765499980000, level: 'error', site: 'dok', kind: 'http', text: 'dok: 500 from /api/decks?[hidden]', error: true},
			{at: 1765499990000, run: 1765499980000, level: 'warn', site: 'dok', step: 'http', text: 'GET decksofkeyforge.com/api/decks: 500 in 120 ms'},
			{at: 1765499985000, run: 1765499980000, level: 'info', site: 'mv', text: 'Master Vault ada: page 1, 0 new decks'},
			{at: 1765400000000, text: 'an old line'}],
		access: {mv: true, dok: true, tco: false},
		reportsAllowed: false,
		lastReport: {version: '2.4.0', browser: 'firefox', errors: [{site: 'dok', kind: 'http', status: 500}]},
	};
	window.amasserSent = [];
	addEventListener('message', (e) => {
		const d = e.data;
		if (!d || d.source !== 'amasser-page') return;
		window.amasserSent.push(d.request.type);
		if (d.request.type === 'SET_SETTINGS') { st.settings = d.request.settings; window.amasserSettings = d.request.settings; }
		if (d.request.type === 'CLEAR_LOG') st.log = [];
		if (d.request.type === 'SYNC_START') Object.assign(st.status, {state: 'running', account: 'dok:d1'});
		if (d.request.type === 'SYNC_ACCOUNT') Object.assign(st.status, {state: 'running', account: d.request.site + ':' + d.request.id});
		if (d.request.type === 'RESET') st.accounts = [];
		if (d.request.type === 'SYNC_CANCEL') Object.assign(st.status, {state: 'idle', account: ''});
		(window.amasserStateDelay ? setTimeout : (f) => f())(() => postMessage({source: 'amasser-ext', id: d.id, result: st}, location.origin), window.amasserStateDelay);
	});
})()`

// amasserSettings checks the sync page without the extension and with the
// fake bridge, and the sync link of the Amasser page. It ends on the Amasser
// page.
func (c *checker) amasserSettings() {
	if !c.open("/sync") {
		return
	}

	// The page waits 1.5 s for the extension, then leaves.
	c.wait(2500 * time.Millisecond)
	got := c.eval(`location.pathname`)
	c.expect("the sync page without the extension goes to the Amasser page", got == "/", got)
	// The Amasser page also waits 1.5 s for the extension.
	got = c.eval(`new Promise(r => setTimeout(() =>
		r(document.getElementById('amasser-off').hidden ? 'hidden' : 'shown'), 2000))`)
	c.expect("the Amasser page from the sync page says how to turn Amasser on", got == "shown", got)
	got = c.eval(`(() => {
		const b = [...document.querySelectorAll('#amasser-off button')];
		return b.length === 1 && b[0].textContent === 'Copy' ? 'ok' : 'got ' + b.length
	})()`)
	c.expect("the Amasser notice has one Copy button", got == "ok", got)
	c.shot("off")

	if c.withScript(fakeAmasserV1) {
		if c.open("/sync") {
			c.wait(500 * time.Millisecond)
			got = c.eval(`location.pathname`)
			c.expect("the sync page with Amasser 1 goes to the Amasser page", got == "/", got)
		}

		c.dropScript()
	}

	amasserReports(c, fakeAmasser, "shown")
	amasserReports(c, strings.Replace(fakeAmasser, "reports: true, ", "", 1), "hidden")

	if !c.withScript(fakeAmasser) {
		return
	}

	defer func() {
		c.dropScript()
		c.open("/")
	}()

	if !c.open("/") {
		return
	}

	got = c.eval(
		`new Promise(r => setTimeout(() => r(String(document.getElementById('amasser-settings-link').hidden)), 300))`,
	)
	c.expect("the Amasser page shows the sync link with the extension", got == "false", got)

	if !c.open("/settings") {
		return
	}

	got = c.eval(`new Promise(r => setTimeout(() => {
		const f = document.getElementById('amasser-form');
		const on = (n) => f.querySelector('[name="' + n + '"]').checked ? n : '-';
		r([
			location.pathname,
			f.hidden ? 'no form' : 'form',
			on('auto'), on('targets.dok'), on('targets.tco'), on('targets.kfc'), on('notes.sync'),
			f.querySelector('[name="notes.winner"]:checked')?.value,
			[...document.querySelectorAll('#amasser-accounts .account')].map(li =>
				li.querySelector('.site').textContent + ':' + li.querySelector('.count').textContent + ':' +
				[...li.querySelectorAll('button')].map(b => b.textContent).join('+')).join(','),
			document.getElementById('amasser-mapping-section').hidden ? 'no mapping' : 'mapping',
			document.querySelectorAll('#amasser-mapping input').length,
		].join(' | '));
	}, 500))`)
	want := "/sync | form | auto | targets.dok | - | targets.kfc | notes.sync | kfc | " +
		"Master Vault:1,200 decks:Resync+Remove,Master Vault:34 decks:Resync+Remove," +
		"KF Cards:1,234 / 1,234 decks synced:Resync+Remove," +
		"Decks of KeyForge:Signed out · 1,200 / 1,234 decks synced:Sign in again+Remove," +
		"The Crucible Online:Not allowed:Allow | mapping | 4"
	c.expect("/settings goes to the sync page, which shows the state", got == want, got)
	c.shot("settings")

	got = c.eval(`new Promise(r => {
		document.querySelector('#amasser-mapping input').click();
		setTimeout(() => r(window.amasserSent.join(' ')), 300);
	})`)
	c.expect("a change sends the settings", strings.HasSuffix(got, "SET_SETTINGS GET_STATE") ||
		strings.Contains(got, "SET_SETTINGS"), got)

	if c.w.mobile {
		over := c.eval(`String(document.documentElement.scrollWidth > window.innerWidth)`)
		c.expect("settings have no horizontal scroll", over == "false", over)
	}

	amasserSync(c)
	amasserAccess(c)
	c.amasserScan()
	c.amasserScanner()
	c.amasserMVTarget()
	c.amasserEnhancedFallback()
	c.amasserCameraStall()
	c.amasserMVOrder()
	c.amasserImport()
	c.amasserRecord()
}

// amasserAccess checks the account list: one card for each account, the
// access of a site on its cards, and a card for a site without an account.
func amasserAccess(c *checker) {
	if !c.open("/sync") {
		return
	}

	got := c.eval(`new Promise(r => setTimeout(() => r([
		document.getElementById('amasser-access-box') === null && document.getElementById('amasser-h-kfc') === null ? 'one list' : 'two lists',
		document.querySelectorAll('#amasser-accounts > li').length,
		document.querySelector('#amasser-accounts [data-site="tco"] .count').textContent,
		[...document.querySelectorAll('#amasser-accounts [data-site="tco"] button')].map(b => b.textContent).join('+'),
	].join(' | ')), 500))`)
	c.expect("the sync page has one list of accounts, with the access on the card of its site",
		got == "one list | 5 | Not allowed | Allow", got)

	got = c.eval(`new Promise(r => {
		document.querySelector('#amasser-accounts [data-site="tco"] button').click();
		setTimeout(() => r(window.amasserSent.at(-1)), 300);
	})`)
	c.expect("Allow asks the extension for the site access page", got == "ALLOW_SITE", got)

	// No access to Master Vault, no KF Cards account, no DoK account.
	c.dropScript()
	fake := strings.Replace(
		fakeAmasser,
		"{site: 'kfc', id: 'k1', username: 'ada', signedOut: false, synced: 1234, expected: 1234},",
		"",
		1,
	)
	fake = strings.Replace(
		fake,
		"{site: 'dok', id: 'd1', username: 'ada-dok', signedOut: true, synced: 1200, expected: 1234},",
		"",
		1,
	)
	fake = strings.Replace(
		fake,
		"access: {mv: true, dok: true, tco: false}",
		"access: {mv: false, dok: true, tco: false}",
		1,
	)
	if !c.withScript(fake) || !c.open("/sync") {
		return
	}

	got = c.eval(`new Promise(r => setTimeout(() => r(
		[...document.querySelectorAll('#amasser-accounts > li')].map(li =>
			li.querySelector('.site').textContent + ':' + li.querySelector('.count').textContent + ':' +
			[...li.querySelectorAll('button')].map(b => b.textContent).join('+')).join(',')), 500))`)
	c.expect(
		"a site without an account has one card, with Allow, Sign in or Connect",
		got == "Master Vault:Not allowed · 1,200 decks:Allow+Remove,Master Vault:Not allowed · 34 decks:Allow+Remove,"+
			"KF Cards:Not connected:Connect,Decks of KeyForge:Not signed in. Sign in on Decks of KeyForge in this browser; Amasser then picks it up.:Sign in,The Crucible Online:Not allowed:Allow",
		got,
	)
	c.dropScript()

	// A newer extension lists only the sites that a sync uses, and says which
	// DoK options DoK refused.
	newer := strings.Replace(
		fake,
		"access: {mv: false",
		"needsSignIn: [], dokFeatures: {notes: false, tags: true}, access: {mv: false",
		1,
	)
	if !c.withScript(newer) || !c.open("/sync") {
		return
	}

	got = c.eval(`new Promise(r => setTimeout(() => r(
		[...document.querySelectorAll('#amasser-accounts > li')].map(li =>
			li.querySelector('.site').textContent).join(',')), 500))`)
	c.expect("a site that no sync uses has no card",
		got == "Master Vault,Master Vault,KF Cards", got)

	got = c.eval(`new Promise(r => setTimeout(() => {
		const n = document.querySelector('input[name="notes.sync"]');
		const t = document.querySelector('input[name="notes.tags"]');
		r([n.disabled, !!n.closest('label').querySelector('.warn-mark'),
			t.disabled, !!t.closest('label').querySelector('.warn-mark')].join(' '));
	}, 500))`)
	c.expect("a refused DoK option has a warning sign, and is grayed out only when unticked",
		got == "false true false false", got)
	c.dropScript()
}

// amasserReports checks the error reports section with a fake extension. An
// Amasser without error reports has no reports setting: the section is
// hidden.
func amasserReports(c *checker, fake, want string) {
	if !c.withScript(fake) {
		return
	}
	defer c.dropScript()

	if !c.open("/sync") {
		return
	}

	got := c.eval(`new Promise(r => setTimeout(() => r(
		getComputedStyle(document.getElementById('amasser-reports')).display === 'none' ? 'hidden' : 'shown'), 500))`)
	c.expect("the error reports section follows the extension ("+want+")", got == want, got)
}

// amasserSync checks the parts of the sync page: a switch for each target
// account that saves the account as off, the error log, and the glow while
// a sync runs.
func amasserSync(c *checker) {
	if !c.open("/sync") {
		return
	}

	got := c.eval(`new Promise(r => setTimeout(() => r([
		document.querySelectorAll('.amasser-tabs').length,
		getComputedStyle(document.querySelector('h1')).position,
		document.querySelectorAll('#amasser-accounts input[data-off]').length,
		document.getElementById('amasser-errors').hidden ? 'no log' : 'log',
		document.getElementById('amasser-h-errors').textContent,
		document.getElementById('amasser-log').textContent,
		getComputedStyle(document.querySelector('.amasser-glow')).opacity,
	].join(' | ')), 500))`)
	c.expect(
		"the sync page has no tabs, a hidden heading, the switches and the errors",
		got == "0 | absolute | 2 | log | Sync log (4 lines, 1 error) | "+
			"── Sync 2025-12-12 00:39:40 UTC ──\n"+
			"00:39:45 INFO  Master Vault ada: page 1, 0 new decks\n"+
			"00:39:50 WARN  GET decksofkeyforge.com/api/decks: 500 in 120 ms\n"+
			"00:40:00 ERROR dok: 500 from /api/decks?[hidden] [http]\n\n"+
			"── Between syncs ──\n"+
			"20:53:20 INFO  an old line | 0",
		got,
	)

	c.expectSelectLook("the site filter of the log", "#amasser-log-site")

	// The filters change the view only: no settings message goes out.
	got = c.eval(`new Promise(r => {
		const sent = window.amasserSent.length;
		const problems = document.getElementById('amasser-log-problems');
		problems.checked = true;
		problems.dispatchEvent(new Event('change', {bubbles: true}));
		const onlyProblems = document.getElementById('amasser-log').textContent;
		const site = document.getElementById('amasser-log-site');
		site.value = 'mv';
		site.dispatchEvent(new Event('change', {bubbles: true}));
		const mvProblems = document.getElementById('amasser-log').textContent;
		problems.checked = false;
		problems.dispatchEvent(new Event('change', {bubbles: true}));
		site.value = '';
		site.dispatchEvent(new Event('change', {bubbles: true}));
		setTimeout(() => r([
			onlyProblems.split('\n').length,
			mvProblems,
			window.amasserSent.length - sent,
		].join(' | ')), 300);
	})`)
	c.expect(
		"the log filters show the problems of one site",
		got == "3 | No line matches the filters. | 0",
		got,
	)

	got = c.eval(`[
		document.getElementById('amasser-reports-firefox').hidden,
		document.getElementById('amasser-last-report-box').hidden,
		document.getElementById('amasser-last-report').textContent.includes('"browser": "firefox"'),
	].join(' | ')`)
	c.expect(
		"the reports show the Firefox consent and the last report",
		got == "false | false | true",
		got,
	)

	got = c.eval(`(() => {
		const user = document.querySelector('#amasser-accounts .user');
		return String(user.getBoundingClientRect().height < 2 * parseFloat(getComputedStyle(user).lineHeight));
	})()`)
	c.expect("an account name takes one line", got == "true" || c.w.mobile, got)

	c.eval(`document.getElementById('amasser-errors').open = true`)
	c.shot("sync")

	got = c.eval(`new Promise(r => {
		document.querySelector('#amasser-accounts input[data-off="dok:d1"]').click();
		setTimeout(() => r(String(document.querySelector('#amasser-accounts input[data-off="dok:d1"]').checked)), 500);
	})`)
	c.expect("an account switch turns the account off", got == "false", got)

	got = c.eval(`new Promise(r => {
		document.getElementById('amasser-clear-log').click();
		setTimeout(() => r(document.getElementById('amasser-log').textContent.startsWith('Nothing yet') &&
			!document.getElementById('amasser-errors').hidden ? 'cleared' : 'still there'), 500);
	})`)
	c.expect("Clear empties the error log", got == "cleared", got)

	got = c.eval(`new Promise(r => {
		document.getElementById('amasser-sync').click();
		setTimeout(() => {
			const b = document.getElementById('amasser-sync');
			const busy = document.querySelector('#amasser-accounts .account.busy');
			r([
				b.textContent.trim(), b.disabled ? 'disabled' : 'enabled',
				getComputedStyle(b.querySelector('.spinner')).display === 'none' ? 'no spinner' : 'spinner',
				document.getElementById('amasser-status').hidden ? 'no line' : 'line',
				busy ? busy.dataset.account + (getComputedStyle(busy.querySelector('.spinner')).display === 'none' ? ' no spinner' : ' spinner') : 'none',
			].join(' | '));
		}, 600);
	})`)
	c.expect(
		"a running sync shows Syncing with a spinner on the button and the account",
		got == "Syncing | disabled | spinner | no line | dok:d1 spinner",
		got,
	)
	c.shot("sync-running")

	got = c.eval(`new Promise(r => {
		document.getElementById('amasser-cancel').click();
		setTimeout(() => r(document.getElementById('amasser-sync').textContent.trim()), 600);
	})`)
	c.expect("a cancel shows Sync now again", got == "Sync now", got)

	got = c.eval(`new Promise(r => {
		const card = document.querySelector('#amasser-accounts .account[data-account="mv:m2"]');
		[...card.querySelectorAll('button')].find(b => b.textContent === 'Resync').click();
		setTimeout(() => {
			const busy = document.querySelector('#amasser-accounts .account.busy');
			r([window.amasserSent.at(-2), busy?.dataset.account,
				busy && getComputedStyle(busy.querySelector('.spinner')).display !== 'none' ? 'spinner' : 'no spinner',
				[...document.querySelectorAll('#amasser-accounts button')].filter(b => b.textContent === 'Resync' && !b.disabled).length,
			].join(' | '));
		}, 600);
	})`)
	c.expect(
		"Resync on a card syncs that account only, with its spinner",
		got == "SYNC_ACCOUNT | mv:m2 | spinner | 0",
		got,
	)
	c.eval(`document.getElementById('amasser-cancel').click()`)

	got = c.eval(`(() => {
		const outside = [...document.querySelectorAll('#amasser-form legend:not(.mk-group-title)')].filter(l =>
			l.getBoundingClientRect().top < l.parentElement.getBoundingClientRect().top + 4).map(l => l.textContent.trim());
		return outside.join(' | ') || 'inside';
	})()`)
	c.expect("each section heading sits inside its box", got == "inside", got)

	got = c.eval(`new Promise(r => {
		const b = document.getElementById('amasser-reset');
		const red = getComputedStyle(b).borderTopColor === getComputedStyle(b).color;
		b.click();
		setTimeout(() => {
			const d = document.getElementById('amasser-reset-dialog');
			const open = d.open && d.matches(':modal');
			document.getElementById('amasser-reset-yes').click();
			setTimeout(() => r([red ? 'red' : 'not red', open ? 'modal' : 'no modal', d.open ? 'open' : 'closed',
				window.amasserSent.slice(-3).includes('RESET') ? 'RESET' : window.amasserSent.join(' ')].join(' | ')), 600);
		}, 300);
	})`)
	c.expect(
		"Clear all Amasser data is red and asks in a modal",
		got == "red | modal | closed | RESET",
		got,
	)
	c.shot("sync-reset")

	// The glow fades in over 4 s: part way after 1 s, full after 4.5 s.
	got = c.eval(`new Promise(r => {
		document.documentElement.classList.add('amasser-syncing');
		const o = () => Number(getComputedStyle(document.querySelector('.amasser-glow')).opacity);
		setTimeout(() => {
			const early = o();
			setTimeout(() => r((early > 0 && early < 1 ? 'fading' : 'jump ' + early) + ' | ' + o()), 3500);
		}, 1000);
	})`)
	c.expect("the glow fades in while a sync runs", got == "fading | 1", got)
	c.shot("sync-glow")

	// A sync end fades the glow out over 4 s, too.
	got = c.eval(`new Promise(r => {
		document.documentElement.classList.remove('amasser-syncing');
		const o = () => Number(getComputedStyle(document.querySelector('.amasser-glow')).opacity);
		setTimeout(() => {
			const early = o();
			setTimeout(() => r((early > 0 && early < 1 ? 'fading' : 'jump ' + early) + ' | ' + o()), 3500);
		}, 1000);
	})`)
	c.expect("the glow fades out when a sync ends", got == "fading | 0", got)
}

// header checks the parts of the header, left to right.
func (c *checker) header() {
	got := c.eval(`(() => {
		const h = document.getElementById('mk-header');
		const mark = h.querySelector('a.mk-mark');
		const svg = mark?.querySelector('svg rect');
		const logo = h.querySelector('.mk-brand .mk-logo-text');
		const parts = [
			mark?.href === 'https://keyforge.cards/' ? 'mark' : 'no mark link',
			svg && svg.getAttribute('fill') === 'var(--primary-container)' ? 'themed' : 'not themed',
			// On the landing page the name is the logo text, so the brand shows it once.
			logo ? (logo.textContent === 'KF Cards' && getComputedStyle(logo).fontFamily.includes('TeutonFett') &&
				logo.nextElementSibling?.classList.contains('mk-brand-sep') ? 'logo' : 'no logo') : 'no logo text',
			h.querySelector('.mk-brand .mk-name')?.textContent.trim(),
			h.querySelector('.mk-middle') ? 'middle' : 'empty',
			h.querySelector('#mk-menu-button') ? 'menu' : 'no menu',
			getComputedStyle(h).position,
		];
		return parts.join(' ');
	})()`)
	logo := "logo"
	if c.p.title == "KF Cards" {
		logo = "no logo text"
	}

	c.expect("header is key, logo, name, empty middle, menu",
		got == "mark themed "+logo+" "+c.p.title+" empty menu sticky", got)

	foot := c.eval(`String(document.querySelectorAll('footer').length)`)
	c.expect("the page has no footer", foot == "0", foot)
}

// common checks the style sheets and the phone width, and takes the
// screenshot of the page.
func (c *checker) common() {
	broken := c.eval(`[...document.styleSheets]
		.filter(s => { try { return s.cssRules.length === 0 } catch { return true } })
		.map(s => s.href).join(',')`)
	sheets := c.eval(`String(document.styleSheets.length)`)
	c.expect("stylesheets load", broken == "" && sheets != "0", sheets+" "+broken)

	if c.w.mobile {
		over := c.eval(`String(document.documentElement.scrollWidth > window.innerWidth)`)
		c.expect("no horizontal scroll", over == "false", over)
	}

	c.shot("dark")
}

// menu checks that the menu button opens the menu with its items.
func (c *checker) menu() {
	_ = chromedp.Run(c.ctx, chromedp.Click("#mk-menu-button", chromedp.ByQuery))
	c.wait(300 * time.Millisecond)

	got := c.eval(
		`(() => { const m = document.getElementById('mk-menu'); return m.matches(':popover-open') + ' ' + [...m.querySelectorAll('.mk-item')].filter(e => e.offsetParent !== null).map(e => e.textContent.trim()).join('|') })()`,
	)
	c.expect(
		"the menu button opens the menu with Sign in first",
		got == "true Sign in|Install app|About|Theme" || got == "true Sign in|Install app|Feedback|About|Theme" ||
			got == "true Sign in|About|Theme" ||
			got == "true Sign in|Feedback|About|Theme",
		got,
	)

	if c.w.mobile {
		c.shot("menu")
	}

	c.eval(`(() => { document.getElementById('mk-menu').hidePopover(); return '' })()`)
}

// about checks the About dialog: the disclaimer, the privacy section and
// the source link.
func (c *checker) about() {
	c.eval(
		`(() => { document.querySelector('#mk-menu [data-mk-open="mk-about"]').click(); return '' })()`,
	)
	c.wait(300 * time.Millisecond)

	got := c.eval(`(() => {
		const d = document.getElementById('mk-about');
		if (!d.open) return 'closed';
		const t = d.innerText;
		const miss = ['Ghost Galaxy does not endorse', 'Privacy policy', 'Terms of use', 'Source code'].filter(w => !t.includes(w));
		const legal = ['https://keyforge.cards/privacy', 'https://keyforge.cards/terms'].filter(u => !d.querySelector('a[href="' + u + '"]'));
		miss.push(...legal);
		const src = [...d.querySelectorAll('a')].find(a => a.textContent === 'Source code')?.href;
		return (miss.join(',') || 'all') + ' ' + src;
	})()`)
	c.expect("About has the disclaimer, privacy, the source link and the legal links",
		got == "all "+c.p.source, got)
	c.shot("about")
	c.eval(`(() => { document.getElementById('mk-about').close(); return '' })()`)
}

// themeDialog checks that t opens the theme dialog, that a tile applies its
// theme at once, and that the mode switch works.
func (c *checker) themeDialog() {
	c.key("t")

	got := c.eval(
		`document.getElementById('mk-theme').open + ' ' + document.querySelectorAll('#mk-theme .mk-tile').length`,
	)
	c.expect("t opens the theme dialog with 17 tiles", got == "true 17", got)

	c.eval(
		`(() => { document.querySelector('#mk-theme .mk-tile[data-mk-tile="brobnar"]').click(); return '' })()`,
	)
	c.wait(200 * time.Millisecond)

	got = c.eval(
		`[document.documentElement.dataset.theme, document.getElementById('mk-theme').open, document.cookie.includes('kf-theme=brobnar')].join(' ')`,
	)
	c.expect("a tile applies its theme and keeps the dialog open", got == "brobnar true true", got)

	c.eval(
		`(() => { document.querySelector('#mk-theme input[data-mk-mode][value="light"]').click(); return '' })()`,
	)
	c.wait(200 * time.Millisecond)

	got = c.eval(
		`document.documentElement.dataset.mode + ' ' + document.cookie.includes('kf-theme-mode=light')`,
	)
	c.expect("the mode switch sets light mode", got == "light true", got)
	c.shot("theme-dialog")

	_ = chromedp.Run(c.ctx, chromedp.Reload(), chromedp.WaitVisible("#mk-header", chromedp.ByQuery))
	got = c.eval(
		`document.documentElement.dataset.theme + ' ' + document.documentElement.dataset.mode`,
	)
	c.expect("the theme and the mode survive a reload", got == "brobnar light", got)

	c.clearCookies()
}

// modes renders the page in dark and in light with no cookie: the System
// default follows the browser.
func (c *checker) modes() {
	for _, mode := range []string{"light", "dark"} {
		c.clearCookies()
		c.scheme(mode)

		if !c.open("/") {
			return
		}

		got := c.eval(`(() => {
			const kind = (el) => { const [r, g, b] = getComputedStyle(el).backgroundColor.match(/\d+/g).map(Number); return (r + g + b) / 3 < 128 ? 'dark' : 'light' };
			return document.documentElement.dataset.mode + ' ' + kind(document.body) + ' ' + kind(document.getElementById('mk-header'));
		})()`)
		c.expect("system "+mode+" mode has "+mode+" surfaces", got == mode+" "+mode+" "+mode, got)

		if mode == "light" {
			c.shot("light")
		}
	}
}

// oldURLs checks the URLs from before the move to the shared frame. Other
// sites and link previews point at them.
func (c *checker) oldURLs() {
	got := c.eval(`(async () => {
		const out = [];
		for (const [p, t] of [['/og.webp', 'image/webp'], ['/favicon.svg', 'image/svg+xml']]) {
			const r = await fetch(p);
			const ok = r.status === 200 && (r.headers.get('content-type') || '').includes(t) && (await r.blob()).size > 100;
			if (!ok) out.push(p + ' ' + r.status);
		}
		return out.join(',') || 'all';
	})()`)
	c.expect("the old URLs answer", got == "all", got)
}

// notFound checks the 404 page: the page of the site with the notice at the
// top, at the same URL.
func (c *checker) notFound() {
	if !c.open("/no-such-page") {
		return
	}

	got := c.eval(
		`[location.pathname, document.querySelector('.mk-not-found-note')?.textContent, document.querySelector('main h1') !== null].join(' / ')`,
	)
	c.expect(
		"the 404 page is the page of the site with the notice",
		got == "/no-such-page / Page not found / true",
		got,
	)
	c.shot("404")
}

// accountPage checks the account page: a signed-out reader gets the sign-in
// link and no call to login; a signed-in reader gets the sections filled
// from login and decks.
func (c *checker) accountPage() {
	c.clearCookies()

	if !c.open("/account") {
		return
	}

	c.wait(300 * time.Millisecond)
	got := c.eval(`[
		!document.getElementById('account-signin').hidden,
		document.getElementById('account-body').hidden,
		document.getElementById('account-signin-link').href.includes('return=')
	].join(' / ')`)
	c.expect("the account page asks a signed-out reader to sign in",
		got == "true / true / true", got)
	c.shot("account-signed-out")

	// The signed-in view needs the stubs of login and decks. A live run has
	// no session, so login answers 401 and the page stays signed out.
	if !c.local {
		c.clearCookies()

		return
	}

	// The signed-in view asks login on purpose: keep those asks out of the
	// signed-out count.
	before := len(*c.asks)

	// The test sign-in of the local build sets the session and the hint.
	if !c.devSignIn("user") || !c.open("/account") {
		return
	}

	got = c.eval(`String(document.cookie.includes('kf_signed_in=1'))`)
	c.expect("the reader has the sign-in hint after the dev sign-in", got == "true", got)

	c.wait(500 * time.Millisecond)
	got = c.eval(`[
		document.getElementById('account-body').hidden,
		document.getElementById('account-name').textContent,
		document.querySelector('[data-share="decks"]').checked,
		document.getElementById('account-share-all').checked,
		document.documentElement.scrollWidth <= innerWidth
	].join(' / ')`)
	c.expect("the account page shows the account of a signed-in reader",
		got == "false / tester / true / true / true", got)

	got = c.eval(`[
		document.querySelectorAll('#account-identities .account-item').length,
		document.querySelectorAll('#account-link-options > *').length,
		document.querySelector('#account-tags .account-chip')?.textContent,
		document.querySelector('#account-fields strong')?.textContent,
		document.getElementById('account-decks-count').textContent,
		document.getElementById('account-profile').getAttribute('href'),
		[...document.querySelectorAll('.account-confirm, #account-reauth')].every((x) => x.offsetParent === null)
	].join(' / ')`)
	c.expect(
		"the account page lists the sign-in methods, the tags and the details",
		got == "2 / 2 / combo / Wins / You marked 3 decks Mine. / https://decks."+liveDomain+"/u/tester / true",
		got,
	)

	// Each row action is an icon button of at least 24 px, and a remove asks
	// in the row.
	got = c.eval(`(() => {
		const b = [...document.querySelectorAll('#account-tags .mk-icon-btn')];
		const small = b.some((x) => x.getBoundingClientRect().height < 24);
		b[1].click();
		const li = document.querySelector('#account-tags li');
		const asked = li.textContent.includes('Remove the tag combo');
		[...li.querySelectorAll('button')].find((x) => x.textContent === 'Cancel').click();
		return [b.length, small, asked, !!li.querySelector('.account-chip')].join(' / ');
	})()`)
	c.expect("the tag row asks before a remove and Cancel puts the row back",
		got == "2 / false / true / true", got)
	c.shot("account")
	*c.asks = (*c.asks)[:before]
	c.clearCookies()
}

// legalPages checks the privacy policy, the terms of use and the Discord bot page in dark and in
// light: the heading, the date and no horizontal
// scroll on a phone. The cookie table scrolls in its own box.
func (c *checker) legalPages() {
	for _, l := range []struct{ path, name, h1, rest string }{
		{"/privacy", "privacy", "Privacy", " | 2027-01-02 | "},
		{"/terms", "terms", "Terms of use", " | 2027-01-02 | "},
		{"/credits", "credits", "Credits", " |  | "},
		{"/discord-bot", "discord-bot", "Discord Bot", " |  | "},
	} {
		for _, mode := range []string{"dark", "light"} {
			c.clearCookies()
			c.scheme(mode)

			if !c.open(l.path) {
				return
			}

			got := c.eval(`(() => {
				const m = document.querySelector('main.mk-legal');
				if (!m) return 'no main';
				const kind = (el) => { const [r, g, b] = getComputedStyle(el).backgroundColor.match(/\d+/g).map(Number); return (r + g + b) / 3 < 128 ? 'dark' : 'light' };
				return [m.querySelector('h1')?.textContent, m.querySelector('.mk-legal-changed time')?.getAttribute('datetime'), kind(document.body)].join(' | ');
			})()`)
			want := l.h1 + l.rest + mode
			c.expect(l.name+" "+mode+" has the heading and the date", got == want, got)

			if c.w.mobile {
				over := c.eval(`String(document.documentElement.scrollWidth > window.innerWidth)`)
				c.expect(l.name+" has no horizontal scroll", over == "false", over)
			}

			c.shot(l.name + "-" + mode)
		}
	}

	c.clearCookies()
	c.scheme("dark")
}
