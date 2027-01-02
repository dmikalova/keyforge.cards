package main

import (
	"encoding/json"
	"strings"
	"time"

	"rsc.io/qr"
)

// scanCode is the text of the QR code of the fake camera. It looks like the
// ID of a deck.
const scanCode = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"

// qrRows draws text as rows of 0 and 1 for the fake camera.
func qrRows(text string) string {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		panic(err)
	}

	rows := make([]string, code.Size)

	for y := range rows {
		var b strings.Builder

		for x := range code.Size {
			if code.Black(x, y) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}

		rows[y] = b.String()
	}

	j, _ := json.Marshal(rows)

	return string(j)
}

// amasserScanner checks the choice of the QR reader (the vendored one, and the reader
// of the browser when that does not load), the camera set-up and the read itself.
func (c *checker) amasserScanner() {
	c.dropScript()

	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	c.wait(800 * time.Millisecond)

	// Each check starts and stops the camera by the buttons, like a person. It answers with
	// the reader that reads, and whether the tap hint is hidden.
	start := func(setup string) string {
		return c.eval(`new Promise(r => {
			` + setup + `
			const note = document.getElementById('scan-camera-note'), video = document.getElementById('scan-video');
			delete video.dataset.reader;
			document.getElementById('scan-camera').click();
			const t0 = Date.now();
			const wait = () => {
				if (!document.getElementById('scan-stage').hidden || note.textContent.startsWith('The camera') || Date.now() - t0 > 8000) {
					setTimeout(() => r([video.dataset.reader || '-', document.getElementById('scan-focus-hint').hidden, note.hidden].join(' | ')), 200);
				} else setTimeout(wait, 100);
			};
			wait();
		})`)
	}
	stop := func() {
		c.eval(`document.getElementById('scan-camera-stop').click()`)
		c.wait(200 * time.Millisecond)
	}

	// The page has no choice of reader, and keeps nothing about one.
	got := c.eval(
		`[document.getElementById('scan-scanner') === null, document.body.innerText.includes('Scanner'),
		Object.keys(localStorage).some(k => k.includes('scan-scanner'))].join(' | ')`,
	)
	c.expect(
		"the scan page has no scanner choice and keeps none",
		got == "true | false | false",
		got,
	)

	// The tile keeps its place while the camera loads: the icon and the label are replaced in
	// the same boxes, and the tile keeps its height.
	got = c.eval(`(() => {
		const tile = document.getElementById('scan-camera');
		const box = () => [tile.querySelector('.scan-tile-icon'), tile.querySelector('.scan-tile-text'), tile]
			.map(e => { const r = e.getBoundingClientRect(); return [r.x, r.y, r.width, r.height].map(Math.round).join(','); }).join(';');
		const shown = () => [...tile.querySelectorAll('.scan-tile-label, .scan-tile-busy')]
			.filter(e => getComputedStyle(e).visibility === 'visible').map(e => e.textContent).join('|');
		const before = box(), label = shown();
		tile.click();
		const during = box(), busy = shown(), spin = getComputedStyle(tile.querySelector('.scan-spin')).visibility;
		return [before === during, label, busy, spin].join(' | ');
	})()`)
	c.expect(
		"while the camera loads the tile keeps its size and the spinner and 'Loading the camera' take the place of the icon and the label",
		got == "true | Scan with camera | Loading the camera | visible",
		got,
	)
	c.wait(3 * time.Second)
	stop()

	// The enhanced reader is the default, even where the browser has a BarcodeDetector.
	got = start(``)
	vendor := c.eval(
		`performance.getEntriesByType('resource').filter(e => e.name.includes('/vendor/')).length + ' ' + window.amasserGumArg`,
	)
	c.expect(
		"the enhanced reader reads by default, and the camera is the back one at 1280x720",
		got == "enhanced | true | true" &&
			strings.HasPrefix(
				vendor,
				`2 {"video":{"facingMode":"environment","width":{"ideal":1280},"height":{"ideal":720}}}`,
			),
		got+" / "+vendor,
	)
	stop()

	// Focus: a camera with focus control gets the continuous mode, 1920x1080 and a hint, and a tap asks for a focus.
	got = start(
		`window.amasserApplied = []; window.amasserCaps = {focusMode: ['manual', 'single-shot', 'continuous'], width: {max: 1920}, height: {max: 1080}};`,
	)
	applied := c.eval(`window.amasserApplied.join(' ')`)
	c.expect(
		"a camera with focus control starts in continuous focus at up to 1920x1080 and shows the tap hint",
		got == "enhanced | false | true" &&
			strings.Contains(
				applied,
				`"ideal":1920`,
			) && strings.Contains(applied, `"focusMode":"continuous"`),
		got+" / "+applied,
	)
	c.eval(
		`document.getElementById('scan-video').dispatchEvent(new MouseEvent('click', {clientX: 50, clientY: 50, bubbles: true}))`,
	)
	c.wait(200 * time.Millisecond)
	applied = c.eval(`window.amasserApplied.join(' ')`)
	c.expect(
		"a tap on the picture asks the camera for one focus",
		strings.Contains(applied, `"focusMode":"single-shot"`),
		applied,
	)
	stop()

	// A camera that refuses the settings still starts.
	got = start(
		`window.amasserApplied = []; window.amasserApplyThrows = true; window.amasserCaps = {focusMode: ['continuous']};`,
	)
	c.expect(
		"a camera that refuses the settings still starts",
		strings.HasPrefix(got, "enhanced"),
		got,
	)
	stop()

	// The tap hint shows only where a tap does something: a single focus or a point of interest.
	got = start(
		`window.amasserApplied = []; window.amasserApplyThrows = false; window.amasserCaps = {focusMode: ['continuous']};`,
	)
	c.eval(
		`document.getElementById('scan-video').dispatchEvent(new MouseEvent('click', {clientX: 50, clientY: 50, bubbles: true}))`,
	)
	c.wait(200 * time.Millisecond)
	applied = c.eval(`window.amasserApplied.join(' ')`)
	c.expect(
		"a camera with only continuous focus shows no tap hint, and a tap changes nothing",
		got == "enhanced | true | true" && !strings.Contains(applied, "single-shot") &&
			!strings.Contains(applied, "pointsOfInterest"),
		got+" / "+applied,
	)
	stop()

	got = start(`window.amasserApplied = []; window.amasserCaps = {focusMode: ['single-shot']};`)
	c.expect(
		"a camera that can focus once shows the tap hint",
		got == "enhanced | false | true",
		got,
	)
	stop()

	got = start(`window.amasserApplied = []; window.amasserCaps = {pointsOfInterest: {}};`)
	c.expect(
		"a camera with a point of interest shows the tap hint",
		got == "enhanced | false | true",
		got,
	)
	stop()

	got = start(
		`window.amasserApplied = []; window.amasserApplyThrows = false; window.amasserCaps = {};`,
	)
	applied = c.eval(`window.amasserApplied.length + ''`)
	c.expect("a camera without focus control gets no setting and no tap hint",
		got == "enhanced | true | true" && applied == "0", got+" / "+applied)
	stop()

	// The enhanced reader does not load: the BarcodeDetector of the browser reads instead.
	c.open("/scan")
	c.wait(800 * time.Millisecond)
	got = start(
		`delete window.amasserCaps; document.getElementById('scan-app').dataset.zxingJs = '/static/js/vendor/missing.js';`,
	)
	c.expect(
		"when the enhanced reader does not load, the reader of the browser reads",
		got == "built-in | true | true",
		got,
	)
	stop()

	// It does not help when the BarcodeDetector cannot read QR codes.
	c.open("/scan")
	c.wait(800 * time.Millisecond)
	got = start(
		`document.getElementById('scan-app').dataset.zxingJs = '/static/js/vendor/missing.js'; BarcodeDetector.getSupportedFormats = async () => ['ean_13'];`,
	)
	c.expect(
		"a BarcodeDetector without qr_code is no fallback: the camera says the reader did not load",
		got == "- | true | false",
		got,
	)
	stop()

	// The enhanced reader comes from this site, compressed.
	c.open("/scan")
	c.wait(800 * time.Millisecond)
	got = start(`delete window.BarcodeDetector;`)
	res := c.eval(
		`JSON.stringify(performance.getEntriesByType('resource').filter(e => e.name.includes('/vendor/')).map(e =>
		[new URL(e.name).origin === location.origin, new URL(e.name).pathname, e.encodedBodySize < e.decodedBodySize]))`,
	)
	c.expect(
		"without BarcodeDetector the enhanced reader reads, and its script and wasm come from this site, compressed",
		got == "enhanced | true | true" &&
			strings.Contains(
				res,
				`[true,"/static/js/vendor/barcode-detector-3.2.6.min.js",true]`,
			) &&
			strings.Contains(res, `[true,"/static/js/vendor/zxing_reader-3.1.9.wasm",true]`),
		got+" / "+res,
	)
	stop()

	// A real read: the enhanced reader finds the QR code that the fake camera shows.
	c.eval(`window.amasserQR = ` + qrRows(scanCode))
	got = c.eval(`new Promise(r => {
		const t0 = Date.now();
		document.getElementById('scan-camera').click();
		const wait = () => {
			const seen = window.amasserTexts || [];
			if (seen.length || Date.now() - t0 > 12000) {
				r([document.getElementById('scan-video').dataset.reader, seen.join(','), seen.length].join(' | '));
			} else setTimeout(wait, 150);
		};
		wait();
	})`)
	c.expect(
		"the enhanced reader reads a QR code from the camera, once",
		got == "enhanced | "+scanCode+" | 1",
		got,
	)
	c.shot("scan-enhanced")

	// A hidden tab stops the camera and its reads.
	got = c.eval(`new Promise(r => {
		Object.defineProperty(document, 'hidden', {configurable: true, value: true});
		document.dispatchEvent(new Event('visibilitychange'));
		const before = (window.amasserTexts || []).length;
		const state = [getComputedStyle(document.getElementById('scan-camera')).display !== 'none', window.amasserTracks.slice(-1)[0].readyState,
			document.getElementById('scan-video').srcObject === null].join(' | ');
		delete document.hidden;
		setTimeout(() => r(state + ' | ' + ((window.amasserTexts || []).length - before)), 1500);
	})`)
	c.expect(
		"a hidden tab stops the enhanced camera and its reads",
		got == "true | ended | true | 0",
		got,
	)

	// A fresh page: a track that ends while the camera starts leaves no camera on the screen, and the tap does nothing.
	if !c.open("/scan") {
		return
	}

	c.wait(800 * time.Millisecond)

	got = c.eval(`new Promise(r => {
		const note = document.getElementById('scan-camera-note');
		window.amasserEndAtOpen = true; window.amasserApplied = []; window.amasserCaps = {focusMode: ['single-shot']};
		document.getElementById('scan-camera').click();
		setTimeout(() => {
			window.amasserEndAtOpen = false;
			const video = document.getElementById('scan-video');
			video.dispatchEvent(new MouseEvent('click', {clientX: 50, clientY: 50, bubbles: true}));
			setTimeout(() => {
				delete window.amasserCaps;
				r([getComputedStyle(document.getElementById('scan-stage')).display, getComputedStyle(document.getElementById('scan-camera')).display,
					note.textContent, window.amasserTracks.slice(-1)[0].readyState, window.amasserApplied.length, video.srcObject === null].join(' | '));
			}, 200);
		}, 1000);
	})`)
	c.expect(
		"a track that ends while the camera starts leaves the tile, a message, and no tap handler",
		got == "none | flex | The camera stopped. Start it again. | ended | 0 | true",
		got,
	)
}

// amasserMVTarget checks that the scan page says which Master Vault account
// gets the decks, beside the code field, from the state of the extension.
func (c *checker) amasserMVTarget() {
	c.dropScript()

	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	const neutral = "MV account: ada, bob | "

	cases := []struct{ name, state, want string }{
		{"fields missing (old extension)", `{}`, neutral},
		{
			"ok",
			`{scanAccount: {id: 'm1', name: 'ada'}, scanAccountState: 'ok'}`,
			"MV account: ada | ",
		},
		{
			"name is text",
			`{scanAccount: {id: 'm1', name: '<b>x</b>'}, scanAccountState: 'ok'}`,
			"MV account: <b>x</b> | ",
		},
		{
			"no-access",
			`{scanAccount: null, scanAccountState: 'no-access'}`,
			" | Allow Master Vault access",
		},
		{
			"signed-out",
			`{scanAccount: null, scanAccountState: 'signed-out'}`,
			" | Sign in to Master Vault",
		},
		{
			"unknown",
			`{scanAccount: null, scanAccountState: 'unknown'}`,
			"MV account: Looking up the account | ",
		},
	}

	for _, tc := range cases {
		c.eval(`window.amasserScanAccount = ` + tc.state)
		// The window gets the focus back: the page asks the extension to look again and reads the state.
		c.wait(1100 * time.Millisecond) // a return is looked at once a second
		c.eval(`window.amasserSent.length = 0; dispatchEvent(new Event('focus'))`)
		c.wait(500 * time.Millisecond)

		got := c.eval(`(() => {
			const t = document.getElementById('scan-mv-text'), f = document.getElementById('scan-code').getBoundingClientRect(),
				r = document.getElementById('scan-mv').getBoundingClientRect();
			const buttons = [...document.querySelectorAll('#scan-mv-actions button')].map(b => b.textContent).join(',');
			return [t.textContent + ' | ' + buttons, t.querySelector('b') === null, r.bottom <= f.top + 1 && f.top - r.bottom < 200, r.right <= window.innerWidth && r.left >= 0,
				document.documentElement.scrollWidth <= window.innerWidth, window.amasserSent.includes('SCAN_REFRESH_ACCOUNT'),
				(document.getElementById('scan-mv').textContent.match(/MV/g) || []).length <= 1].join(' | ');
		})()`)
		c.expect(
			"the scan page says which Master Vault account gets the decks ("+tc.name+"): above the code field, as text, after asking for a refresh",
			got == tc.want+" | true | true | true | true | true | true",
			got,
		)

		if tc.name == "ok" {
			c.shot("scan-mv-target")

			// The label is bold and the name is not.
			got = c.eval(`(() => {
				const t = document.getElementById('scan-mv-text'), s = t.querySelector('strong'), n = t.querySelector('.scan-mv-name');
				return [s.textContent, Number(getComputedStyle(s).fontWeight) >= 600, n.textContent, Number(getComputedStyle(n).fontWeight) < 600,
					t.querySelector('.scan-spin') === null].join(' | ');
			})()`)
			c.expect(
				"the line shows the bold label MV account: and the name in normal weight, with no spinner",
				got == "MV account: | true | ada | true | true",
				got,
			)
		}

		if tc.name == "unknown" {
			got = c.eval(`(() => {
				const t = document.getElementById('scan-mv-text'), s = t.querySelector('.scan-spin');
				return [t.firstElementChild.textContent, s !== null, s !== null && t.firstElementChild.compareDocumentPosition(s) & Node.DOCUMENT_POSITION_FOLLOWING ? 'after' : 'before',
					document.getElementById('scan-mv-actions').children.length].join(' | ');
			})()`)
			c.expect(
				"while the account is being read a spinner follows the label",
				got == "MV account: | true | after | 0",
				got,
			)
		}
	}

	// On a return the extension looks again and the state is read once; a status of a change updates the line too.
	c.wait(1100 * time.Millisecond)
	got := c.eval(`new Promise(r => {
		const line = () => document.getElementById('scan-mv-text').textContent + ' | ' + [...document.querySelectorAll('#scan-mv-actions button')].map(b => b.textContent).join(',');
		window.amasserScanAccount = {scanAccount: {id: 'm2', name: 'bob'}, scanAccountState: 'ok'};
		window.amasserSent.length = 0; window.amasserRefreshed = 0;
		dispatchEvent(new Event('focus'));
		setTimeout(() => {
			const viaRefresh = line(), reads = window.amasserSent.filter(t => t === 'GET_STATE').length;
			window.postMessage({source: 'amasser-ext', type: 'SCAN_CHANGED', status: {left: 0, etaMs: 0, banner: '', scanAccount: null, scanAccountState: 'signed-out'}}, location.origin);
			setTimeout(() => r([viaRefresh, reads, window.amasserRefreshed, line()].join(' | ')), 300);
		}, 400);
	})`)
	c.expect(
		"the answer of the refresh and the status of a change update the account line",
		got == "MV account: bob |  | 1 | 1 |  | Sign in to Master Vault",
		got,
	)

	// An extension without the capability is not asked to refresh.
	c.dropScript()

	if !c.withScript(strings.Replace(fakeScan(), " scan-account", "", 1)) || !c.open("/scan") {
		return
	}

	c.wait(1100 * time.Millisecond)
	got = c.eval(
		`(() => { window.amasserSent.length = 0; dispatchEvent(new Event('focus')); return new Promise(r => setTimeout(() => r(window.amasserSent.join(',')), 400)); })()`,
	)
	c.expect(
		"an extension without scan-account is not asked to refresh the account",
		!strings.Contains(got, "SCAN_REFRESH_ACCOUNT") && strings.Contains(got, "GET_STATE"),
		got,
	)

	// The empty slot line above the field takes no room.
	got = c.eval(
		`(() => { const s = document.getElementById('scan-slot').getBoundingClientRect(), m = document.getElementById('scan-mv').getBoundingClientRect(), f = document.getElementById('scan-code').getBoundingClientRect(); return [s.width <= 1 && s.height <= 1, f.top - m.bottom < 90].join(' | '); })()`,
	)
	c.expect(
		"the line for the screen reader takes no room, so no gap opens above the deck code field",
		got == "true | true",
		got,
	)

	c.dropScript()
}

// amasserEnhancedFallback checks what happens when the enhanced reader cannot
// load, in a browser that has no reader of its own: the camera says so and
// what to do instead.
func (c *checker) amasserEnhancedFallback() {
	c.dropScript()

	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	c.wait(600 * time.Millisecond)

	try := func(setup string) string {
		return c.eval(`new Promise(r => {
			delete window.BarcodeDetector;
			` + setup + `
			const note = document.getElementById('scan-camera-note');
			document.getElementById('scan-camera').click();
			const t0 = Date.now();
			const wait = () => {
				if (!document.getElementById('scan-stage').hidden || note.textContent.startsWith('The ') || Date.now() - t0 > 8000) {
					setTimeout(() => r(note.textContent), 200);
				} else setTimeout(wait, 100);
			};
			wait();
		})`)
	}

	breaks := []struct{ name, js, reason string }{
		{
			"no WebAssembly",
			`Object.defineProperty(window, 'WebAssembly', {configurable: true, value: undefined});`,
			"this browser blocks WebAssembly",
		},
		{
			"a script that 404s",
			`document.getElementById('scan-app').dataset.zxingJs = '/static/js/vendor/missing.js';`,
			"the file did not load",
		},
	}

	for _, b := range breaks {
		c.open("/scan")
		c.wait(600 * time.Millisecond)

		got := try(b.js)
		c.expect(
			"without a reader in the browser, "+b.name+" says the QR reader did not load and what to do",
			got == "The camera did not start: The QR reader did not load ("+b.reason+"). Type the code, or use a USB scanner.",
			got,
		)
	}
}

// amasserMVOrder checks the line of the Master Vault account when events crowd
// together: one look for each return, a steady box, and answers in any order.
func (c *checker) amasserMVOrder() {
	c.dropScript()

	// Not allowed: the Allow button is there to keep its focus.
	denied := strings.Replace(fakeScan(), "access: {mv: true,", "access: {mv: false,", 1)
	if !c.withScript(denied) || !c.open("/scan") {
		return
	}

	c.wait(900 * time.Millisecond)

	// Focus and visibilitychange together are one look: one refresh, one read.
	got := c.eval(`new Promise(r => {
		window.amasserSent.length = 0;
		dispatchEvent(new Event('focus')); document.dispatchEvent(new Event('visibilitychange'));
		setTimeout(() => r([window.amasserSent.filter(t => t === 'SCAN_REFRESH_ACCOUNT').length, window.amasserSent.filter(t => t === 'GET_STATE').length].join(',')), 600);
	})`)
	c.expect(
		"a return with focus and visibilitychange asks for one refresh and one read",
		got == "1,1",
		got,
	)

	// The top line follows the grant: after Allow in another tab the state is read again.
	got = c.eval(`new Promise(r => {
		const box = document.getElementById('scan-mv');
		const before = box.textContent;
		window.amasserAllowNow = true;
		setTimeout(() => r(before), 0);
	})`)
	c.expect(
		"while not allowed the top line says so",
		strings.Contains(got, "Allow Master Vault access") && !strings.Contains(got, "MV"),
		got,
	)

	// Several changes do not touch the box or the line, so the focus stays on Allow.
	got = c.eval(`new Promise(r => {
		const allow = [...document.querySelectorAll('#scan-mv button')].find(b => b.textContent === 'Allow Master Vault access');
		allow.focus();
		let mutations = 0;
		const obs = new MutationObserver((m) => { mutations += m.length; });
		obs.observe(document.getElementById('scan-mv'), {childList: true, subtree: true, characterData: true});
		obs.observe(document.getElementById('scan-mv-text'), {childList: true, subtree: true, characterData: true});
		const push = () => window.postMessage({source: 'amasser-ext', type: 'SCAN_CHANGED', status: {left: 0, etaMs: 0, banner: '', scanAccount: null, scanAccountState: 'no-access'}}, location.origin);
		push(); // the first one may set the line
		setTimeout(() => {
			mutations = 0;
			push(); push(); push();
			setTimeout(() => r([document.activeElement === allow, allow.isConnected, mutations].join(' | ')), 400);
		}, 300);
	})`)
	c.expect(
		"several changes leave the Allow button, its focus and the text as they are",
		got == "true | true | 0",
		got,
	)

	// Answers in any order: an older answer does not replace a newer one, not even for a moment.
	c.wait(1100 * time.Millisecond)
	got = c.eval(`new Promise(r => {
		const target = document.getElementById('scan-mv-text');
		const seen = [];
		new MutationObserver(() => seen.push(target.textContent)).observe(target, {childList: true, subtree: true, characterData: true});
		window.amasserScanAccount = {scanAccount: {id: 'm1', name: 'ada'}, scanAccountState: 'ok'};
		window.amasserRefreshDelay = 700;
		dispatchEvent(new Event('focus')); // the refresh is asked first, with ada, and answers last
		setTimeout(() => {
			window.amasserScanAccount = {scanAccount: null, scanAccountState: 'signed-out'};
			window.postMessage({source: 'amasser-ext', type: 'SCAN_CHANGED', status: {left: 0, etaMs: 0, banner: '', scanAccount: null, scanAccountState: 'signed-out'}}, location.origin);
		}, 100);
		setTimeout(() => {
			window.amasserRefreshDelay = 0;
			r([target.textContent + '+' + [...document.querySelectorAll('#scan-mv-actions button')].map(b => b.textContent).join(','), seen.some(t => t.includes('ada')), window.amasserRefreshed > 0].join(' | '));
		}, 1800);
	})`)
	c.expect(
		"an older answer of the refresh does not replace a newer change, not even for a moment",
		got == "+Sign in to Master Vault | false | true",
		got,
	)

	// scanAccountAt: the later look wins whatever the order of the answers, and a missing or 0 time falls back to the order of asking.
	c.wait(1100 * time.Millisecond)
	got = c.eval(`new Promise(r => {
		const line = () => { const b = [...document.querySelectorAll('#scan-mv-actions button')].map(b => b.textContent).join(','); return document.getElementById('scan-mv-text').textContent + (b ? '+' + b : ''); };
		const push = (state, at, name) => window.postMessage({source: 'amasser-ext', type: 'SCAN_CHANGED', status: {left: 0, etaMs: 0, banner: '',
			scanAccount: name ? {id: 'x', name} : null, scanAccountState: state, ...(at === undefined ? {} : {scanAccountAt: at})}}, location.origin);
		const steps = [];
		const step = (fn) => new Promise(ok => { fn(); setTimeout(ok, 120); }).then(() => steps.push(line()));
		step(() => push('ok', 1000, 'ada'))
			.then(() => step(() => push('signed-out', 900)))            // a later message with an older look: dropped
			.then(() => step(() => push('ok', 2000, 'bob')))            // a newer look: applied
			.then(() => step(() => push('no-access', 0)))               // 0: the order of asking counts, so it applies
			.then(() => step(() => push('ok', undefined, 'cy')))        // missing: the same
			.then(() => r(steps.join(' / ')));
	})`)
	c.expect(
		"the account line follows scanAccountAt: an older look is dropped, a newer one applies, a missing or 0 time uses the order",
		got == "MV account: ada / MV account: ada / MV account: bob / +Allow Master Vault access / MV account: cy",
		got,
	)

	// A change before the first state touches the line under the field, and not the box.
	c.dropScript()

	if !c.withScript("window.amasserStateDelay = 1500;"+denied) || !c.open("/scan") {
		return
	}

	c.wait(500 * time.Millisecond)
	got = c.eval(`new Promise(r => {
		window.postMessage({source: 'amasser-ext', type: 'SCAN_CHANGED', status: {left: 0, etaMs: 0, banner: '', scanAccount: {id: 'm2', name: 'bob'}, scanAccountState: 'ok'}}, location.origin);
		setTimeout(() => {
			const shown = () => document.getElementById('scan-mv-text').textContent + ' + ' + [...document.querySelectorAll('#scan-mv-actions button')].map(b => b.textContent).join(',');
			const early = shown();
			setTimeout(() => r(early + ' || ' + shown()), 1500);
		}, 200);
	})`)
	c.expect(
		"a change before the first state sets the account on the line, and the state keeps it",
		got == "MV account: bob +  || MV account: bob + ",
		got,
	)

	c.dropScript()
}

// amasserRecord checks the Master Vault record options of the sync page: they
// show only for an extension that has the capability and the setting, they are
// read and written like the other settings, and they look like the other
// options of the new components.
func (c *checker) amasserRecord() {
	c.dropScript()

	// An extension without them: the section is hidden and the settings have no record.
	if !c.withScript(fakeAmasser) || !c.open("/sync") {
		return
	}

	c.wait(900 * time.Millisecond)
	c.eval(`document.querySelector('input[name="links.dok"]').click()`)
	c.wait(400 * time.Millisecond)

	got := c.eval(
		`[document.getElementById('amasser-record').offsetParent === null, JSON.stringify(window.amasserSettings).includes('record')].join(' | ')`,
	)
	c.expect(
		"an extension without the record setting has no Master Vault record section and is sent none",
		got == "true | false",
		got,
	)

	c.dropScript()

	with := strings.Replace(
		strings.Replace(
			fakeAmasser,
			"dataset.amasser = '2.0.0'",
			"dataset.amasser = '2.5.0', document.documentElement.dataset.amasserCapabilities = 'mv-record-settings'",
			1,
		),
		"notes: {sync: true, winner: 'kfc'},",
		"notes: {sync: true, winner: 'kfc'}, record: {mode: 'mv', notes: false},",
		1,
	)
	if !c.withScript(with) || !c.open("/sync") {
		return
	}

	c.wait(900 * time.Millisecond)

	got = c.eval(`(() => {
		const sec = document.getElementById('amasser-record');
		const checked = [...sec.querySelectorAll('input:checked')].map(i => i.name + '=' + i.value).join(',');
		const st = (e) => getComputedStyle(e).fontSize + '/' + getComputedStyle(e).fontWeight;
		const ch = [...sec.querySelectorAll('.mk-choice')];
		return [sec.offsetParent !== null, sec.querySelector('legend').textContent, sec.querySelector('.mk-list-note').textContent,
			ch.map(l => l.textContent.trim()).join(' / '), checked, ch.every(l => st(l) === st(ch[0])), st(ch[0]),
			document.documentElement.scrollWidth <= window.innerWidth].join(' | ');
	})()`)
	c.expect(
		"the Master Vault record section shows for an extension that has it, with the settings read",
		got == "true | Master Vault record | When Master Vault and KF Cards have different wins, losses or notes, keep: | "+
			"Both: nothing is overwritten / Master Vault / KF Cards / Copy Master Vault notes (one request per deck) | record.mode=mv | true | 16px/400 | true",
		got,
	)
	c.shot("sync-record")

	got = c.eval(`new Promise(r => {
		document.querySelector('input[name="record.mode"][value=kfc]').click();
		setTimeout(() => {
			document.querySelector('input[name="record.notes"]').click();
			setTimeout(() => {
				const s = window.amasserSettings;
				r([s.record.mode, s.record.notes, s.notes.winner, s.notes.sync, s.links.dok].join(' | '));
			}, 400);
		}, 400);
	})`)
	c.expect(
		"a change of the record options is written with the other settings, which stay as they were",
		got == "kfc | true | kfc | true | true",
		got,
	)

	c.dropScript()
}

// amasserCameraStall checks a reader download that stalls: the camera falls
// back to the reader of the browser, or says so and can be tried again, and a
// click on the tile while it loads cancels the start.
func (c *checker) amasserCameraStall() {
	c.dropScript()

	if !c.withScript(fakeScan()) {
		return
	}

	// The script of the reader never loads (no request, no answer).
	const stall = `Object.defineProperty(HTMLScriptElement.prototype, 'src', {configurable: true, set(v) {}, get() { return ''; }});
		document.getElementById('scan-app').dataset.zxingTimeout = '`

	run := func(setup, ms string) string {
		c.open("/scan")
		c.wait(800 * time.Millisecond)

		return c.eval(`new Promise(r => {
			` + stall + ms + `';
			` + setup + `
			const note = document.getElementById('scan-camera-note'), video = document.getElementById('scan-video'), tile = document.getElementById('scan-camera');
			tile.click();
			const t0 = Date.now();
			const wait = () => {
				if (!document.getElementById('scan-stage').hidden || note.textContent.startsWith('The camera') || Date.now() - t0 > 6000) {
					setTimeout(() => r([video.dataset.reader || '-', note.textContent, tile.classList.contains('busy'), tile.getAttribute('aria-busy')].join(' | ')), 200);
				} else setTimeout(wait, 100);
			};
			wait();
		})`)
	}

	var got string

	got = run(``, "300")
	c.expect(
		"when the download of the reader stalls, the reader of the browser reads",
		got == "built-in |  | false | ",
		got,
	)

	got = run(`delete window.BarcodeDetector;`, "300")
	c.expect(
		"without a reader in the browser a stalled download says so, and the tile is free to try again",
		got == "- | The camera did not start: The QR reader did not load (the download was too slow). Type the code, or use a USB scanner. | false | ",
		got,
	)

	// A camera that another app holds rejects with AbortError (Firefox) without any cancel: the message shows.
	c.open("/scan")
	c.wait(800 * time.Millisecond)

	got = c.eval(`new Promise(r => {
		window.amasserGumAbort = true;
		const tile = document.getElementById('scan-camera'), note = document.getElementById('scan-camera-note');
		tile.click();
		setTimeout(() => r([note.textContent, note.hidden, tile.classList.contains('busy')].join(' | ')), 600);
	})`)
	c.expect(
		"a camera that fails with AbortError without a cancel shows the message",
		got == "The camera did not start: Starting videoinput failed | false | false",
		got,
	)

	// Cancel: a click on the tile while it loads ends the start, and the camera does not come up later.
	c.open("/scan")
	c.wait(800 * time.Millisecond)

	got = c.eval(`new Promise(r => {
		` + stall + `20000';
		const tile = document.getElementById('scan-camera'), note = document.getElementById('scan-camera-note');
		tile.click();
		const busy = tile.classList.contains('busy');
		setTimeout(() => {
			const cancel = getComputedStyle(tile.querySelector('.scan-tile-cancel')).visibility;
			tile.click();
			setTimeout(() => r([busy, cancel, tile.classList.contains('busy'), document.getElementById('scan-stage').hidden, note.hidden, (window.amasserTracks || []).length].join(' | ')), 600);
		}, 300);
	})`)
	c.expect(
		"a click on the tile while the camera loads cancels the start, with no camera and no message",
		got == "true | visible | false | true | true | 0",
		got,
	)

	c.dropScript()
}
