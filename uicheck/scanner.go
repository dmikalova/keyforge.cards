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

// amasserScanner checks the choice of the QR reader, the camera set-up and
// the enhanced reader (barcode-detector with zxing-wasm, from /static).
func (c *checker) amasserScanner() {
	c.dropScript()

	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	defer c.eval(`localStorage.removeItem('scan-scanner')`)

	c.wait(800 * time.Millisecond)

	// Each check starts and stops the camera by the buttons, like a person.
	start := func(setup string) string {
		return c.eval(`new Promise(r => {
			localStorage.setItem('scan-scanner', 'auto');
			` + setup + `
			const note = document.getElementById('scan-camera-note');
			document.getElementById('scan-camera').click();
			const t0 = Date.now();
			const wait = () => {
				if (!document.getElementById('scan-stage').hidden || note.textContent.startsWith('The camera') || Date.now() - t0 > 8000) {
					setTimeout(() => r([note.textContent, document.getElementById('scan-focus-hint').hidden].join(' | ')), 200);
				} else setTimeout(wait, 100);
			};
			wait();
		})`)
	}
	stop := func() {
		c.eval(`document.getElementById('scan-camera-stop').click()`)
		c.wait(200 * time.Millisecond)
	}

	// With nothing stored the choice is Enhanced; a stored value is kept; garbage falls back to Enhanced.
	def := c.eval(`(() => {
		const out = [];
		for (const v of [null, 'auto', 'builtin', 'enhanced', 'nonsense', '']) {
			if (v === null) localStorage.removeItem('scan-scanner'); else localStorage.setItem('scan-scanner', v);
			out.push(scanCamera.mode());
		}
		localStorage.removeItem('scan-scanner');
		return out.join(',');
	})()`)
	c.expect(
		"the scanner is Enhanced when nothing is stored, a stored choice is kept, garbage falls back to Enhanced",
		def == "enhanced,auto,builtin,enhanced,enhanced,enhanced",
		def,
	)

	// Auto uses the reader of the browser when it has one. The enhanced reader stays unloaded.
	got := start(`document.getElementById('scan-scanner').value = 'auto';`)
	vendor := c.eval(
		`performance.getEntriesByType('resource').filter(e => e.name.includes('/vendor/')).length + ' ' +
		document.getElementById('scan-scanner').value + ' ' + window.amasserGumArg`,
	)
	c.expect(
		"Auto uses the built-in reader, loads nothing of the enhanced one, and asks for the back camera at 1280x720",
		got == "Scanner: built-in | true" &&
			vendor == `0 auto {"video":{"facingMode":"environment","width":{"ideal":1280},"height":{"ideal":720}}}`,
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
		got == "Scanner: built-in | false" &&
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

	// A camera that refuses the settings still starts. A camera without focus control shows no hint.
	got = start(
		`window.amasserApplied = []; window.amasserApplyThrows = true; window.amasserCaps = {focusMode: ['continuous']};`,
	)
	c.expect(
		"a camera that refuses the settings still starts",
		strings.HasPrefix(got, "Scanner: built-in"),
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
		got == "Scanner: built-in | true" && !strings.Contains(applied, "single-shot") &&
			!strings.Contains(applied, "pointsOfInterest"),
		got+" / "+applied,
	)
	stop()

	got = start(`window.amasserApplied = []; window.amasserCaps = {focusMode: ['single-shot']};`)
	c.expect(
		"a camera that can focus once shows the tap hint",
		got == "Scanner: built-in | false",
		got,
	)
	stop()

	got = start(`window.amasserApplied = []; window.amasserCaps = {pointsOfInterest: {}};`)
	c.expect(
		"a camera with a point of interest shows the tap hint",
		got == "Scanner: built-in | false",
		got,
	)
	stop()

	got = start(
		`window.amasserApplied = []; window.amasserApplyThrows = false; window.amasserCaps = {};`,
	)
	applied = c.eval(`window.amasserApplied.length + ''`)
	c.expect("a camera without focus control gets no setting and no tap hint",
		got == "Scanner: built-in | true" && applied == "0", got+" / "+applied)
	stop()

	// A browser without the reader: Auto takes the enhanced one, from this site.
	got = start(`delete window.amasserCaps; delete window.BarcodeDetector;`)
	res := c.eval(
		`JSON.stringify(performance.getEntriesByType('resource').filter(e => e.name.includes('/vendor/')).map(e =>
		[new URL(e.name).origin === location.origin, new URL(e.name).pathname, e.encodedBodySize < e.decodedBodySize]))`,
	)
	c.expect(
		"Auto takes the enhanced reader without BarcodeDetector, and loads its script and wasm from this site, compressed",
		got == "Scanner: enhanced | true" &&
			strings.Contains(
				res,
				`[true,"/static/js/vendor/barcode-detector-3.2.6.min.js",true]`,
			) &&
			strings.Contains(res, `[true,"/static/js/vendor/zxing_reader-3.1.9.wasm",true]`),
		got+" / "+res,
	)
	stop()

	// Built-in without a reader says so.
	got = start(
		`localStorage.setItem('scan-scanner', 'builtin'); document.getElementById('scan-scanner').value = 'builtin'; document.getElementById('scan-scanner').dispatchEvent(new Event('change'));`,
	)
	c.expect("Built-in without a reader of the browser says so",
		strings.Contains(got, "no built-in QR reader"), got)

	// The choice is kept, and a change while the camera runs starts it again with the other reader.
	c.eval(
		`document.getElementById('scan-scanner').value = 'enhanced'; document.getElementById('scan-scanner').dispatchEvent(new Event('change'))`,
	)
	stored := c.eval(`localStorage.getItem('scan-scanner')`)
	c.open("/scan")
	c.wait(800 * time.Millisecond)
	got = c.eval(`document.getElementById('scan-scanner').value`)
	c.expect(
		"the scanner choice is kept in the browser",
		stored == "enhanced" && got == "enhanced",
		stored+" / "+got,
	)

	// A real read: the enhanced reader finds the QR code that the fake camera shows.
	c.eval(`window.amasserQR = ` + qrRows(scanCode))
	got = c.eval(`new Promise(r => {
		const t0 = Date.now();
		document.getElementById('scan-camera').click();
		const wait = () => {
			const seen = window.amasserTexts || [];
			if (seen.length || Date.now() - t0 > 12000) {
				r([document.getElementById('scan-camera-note').textContent, seen.join(','), seen.length].join(' | '));
			} else setTimeout(wait, 150);
		};
		wait();
	})`)
	c.expect(
		"the enhanced reader reads a QR code from the camera, once",
		got == "Scanner: enhanced | "+scanCode+" | 1",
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

	// A fresh page for the start and restart checks: the built-in reader of the fake.
	if !c.open("/scan") {
		return
	}

	c.wait(800 * time.Millisecond)

	// A change of the reader while the camera runs starts it again with the other one: the first camera
	// ends, and one loop reads, not two.
	got = c.eval(`new Promise(r => {
		const sel = document.getElementById('scan-scanner'), note = document.getElementById('scan-camera-note');
		const pick = (v) => { sel.value = v; sel.dispatchEvent(new Event('change')); };
		pick('builtin');
		document.getElementById('scan-camera').click();
		setTimeout(() => {
			const first = window.amasserTracks.slice(-1)[0], before = note.textContent;
			pick('enhanced');
			const t0 = Date.now();
			const wait = () => {
				if (note.textContent === 'Scanner: enhanced' || Date.now() - t0 > 10000) {
					let builtin = 0, enhanced = 0, frames = 0;
					const od = BarcodeDetector.prototype.detect;
					BarcodeDetector.prototype.detect = function () { builtin++; return od.apply(this, arguments); };
					const oe = BarcodeDetectionAPI.BarcodeDetector.prototype.detect;
					BarcodeDetectionAPI.BarcodeDetector.prototype.detect = function () { enhanced++; return oe.apply(this, arguments); };
					const video = document.getElementById('scan-video');
					const count = () => { frames++; video.requestVideoFrameCallback(count); };
					video.requestVideoFrameCallback(count);
					setTimeout(() => r([first.readyState, before, note.textContent, window.amasserGum, builtin, enhanced >= 3, enhanced <= frames + 2,
						getComputedStyle(document.getElementById('scan-camera')).display].join(' | ')), 2000);
				} else setTimeout(wait, 100);
			};
			wait();
		}, 800);
	})`)
	c.expect(
		"a change of the scanner while the camera runs restarts it: first track ended, one loop reads",
		got == "ended | Scanner: built-in | Scanner: enhanced | 2 | 0 | true | true | none",
		got,
	)
	stop()

	// A track that ends while the camera starts leaves no camera on the screen, and the tap does nothing.
	got = c.eval(`new Promise(r => {
		const sel = document.getElementById('scan-scanner'), note = document.getElementById('scan-camera-note');
		sel.value = 'builtin'; sel.dispatchEvent(new Event('change'));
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

	// A change of the scanner while the camera starts is not lost.
	got = c.eval(`new Promise(r => {
		const sel = document.getElementById('scan-scanner'), note = document.getElementById('scan-camera-note');
		const pick = (v) => { sel.value = v; sel.dispatchEvent(new Event('change')); };
		pick('builtin');
		const gum = window.amasserGum, first = () => window.amasserTracks[window.amasserTracks.length - 1];
		window.amasserGumDelay = 800;
		document.getElementById('scan-camera').click();
		const firstTrack = () => window.amasserTracks.find((t, i) => i === window.amasserTracks.length - 1);
		setTimeout(() => {
			pick('enhanced');
			const t0 = Date.now();
			const wait = () => {
				if (note.textContent === 'Scanner: enhanced' || Date.now() - t0 > 12000) {
					window.amasserGumDelay = 0;
					r([window.amasserGum - gum, window.amasserTracks[window.amasserTracks.length - 2].readyState, note.textContent,
						getComputedStyle(document.getElementById('scan-stage')).display !== 'none'].join(' | '));
				} else setTimeout(wait, 100);
			};
			wait();
		}, 150);
	})`)
	c.expect("a change of the scanner while the camera starts starts it again with the new one",
		got == "2 | ended | Scanner: enhanced | true", got)
	stop()
}

// amasserMVTarget checks that the scan page says which Master Vault account
// gets the decks, beside the code field, from the state of the extension.
func (c *checker) amasserMVTarget() {
	c.dropScript()

	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	const neutral = "Decks register to the Master Vault account that is signed in on keyforgegame.com."

	cases := []struct{ name, state, want string }{
		{
			"ok",
			`{scanAccount: {id: 'm1', name: 'ada'}, scanAccountState: 'ok'}`,
			"Decks register to the Master Vault account ada.",
		},
		{
			"name is text",
			`{scanAccount: {id: 'm1', name: '<b>x</b>'}, scanAccountState: 'ok'}`,
			"Decks register to the Master Vault account <b>x</b>.",
		},
		{
			"no-access",
			`{scanAccount: null, scanAccountState: 'no-access'}`,
			"Amasser has no access to Master Vault yet. Allow it above.",
		},
		{
			"signed-out",
			`{scanAccount: null, scanAccountState: 'signed-out'}`,
			"Sign in to Master Vault (keyforgegame.com) first.",
		},
		{"unknown", `{scanAccount: null, scanAccountState: 'unknown'}`, neutral},
		{"fields missing (old extension)", `{}`, neutral},
	}

	for _, tc := range cases {
		c.eval(`window.amasserScanAccount = ` + tc.state)
		// The window gets the focus back: the page asks the extension to look again and reads the state.
		c.wait(1100 * time.Millisecond) // a return is looked at once a second
		c.eval(`window.amasserSent.length = 0; dispatchEvent(new Event('focus'))`)
		c.wait(500 * time.Millisecond)

		got := c.eval(`(() => {
			const t = document.getElementById('scan-mv-target'), f = document.getElementById('scan-code').getBoundingClientRect(), r = t.getBoundingClientRect();
			return [t.textContent, t.querySelector('b') === null, r.top >= f.bottom - 1 && r.top - f.bottom < 80, r.right <= window.innerWidth && r.left >= 0,
				document.documentElement.scrollWidth <= window.innerWidth, window.amasserSent.includes('SCAN_REFRESH_ACCOUNT'),
				document.getElementById('scan-mv').textContent.startsWith('Master Vault: ')].join(' | ');
		})()`)
		c.expect(
			"the scan page says which Master Vault account gets the decks ("+tc.name+"): under the code field, as text, after asking for a refresh",
			got == tc.want+" | true | true | true | true | true | true",
			got,
		)

		if tc.name == "ok" {
			c.shot("scan-mv-target")
		}
	}

	// On a return the extension looks again and the state is read once; a status of a change updates the line too.
	c.wait(1100 * time.Millisecond)
	got := c.eval(`new Promise(r => {
		const line = () => document.getElementById('scan-mv-target').textContent;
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
		got == "Decks register to the Master Vault account bob. | 1 | 1 | Sign in to Master Vault (keyforgegame.com) first.",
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
		`(() => { const s = document.getElementById('scan-slot').getBoundingClientRect(), m = document.getElementById('scan-mv').getBoundingClientRect(), f = document.getElementById('scan-code').getBoundingClientRect(); return [s.height, f.top - m.bottom < 90].join(' | '); })()`,
	)
	c.expect(
		"the empty slot line takes no height, so no gap opens above the deck code field",
		got == "0 | true",
		got,
	)

	c.dropScript()
}

// amasserEnhancedFallback checks what happens when the enhanced reader cannot
// load: the default falls back to the built-in reader, an explicit choice says so.
func (c *checker) amasserEnhancedFallback() {
	c.dropScript()

	if !c.withScript(fakeScan()) || !c.open("/scan") {
		return
	}

	defer c.eval(`localStorage.removeItem('scan-scanner')`)

	c.wait(600 * time.Millisecond)

	try := func(setup string) string {
		return c.eval(`new Promise(r => {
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
	stop := func() {
		c.eval(
			`document.getElementById('scan-camera-stop').hidden || document.getElementById('scan-camera-stop').click()`,
		)
		c.wait(200 * time.Millisecond)
	}
	reload := func() {
		c.open("/scan")
		c.wait(600 * time.Millisecond)
	}

	// The two failures: no WebAssembly, and a script that is not there.
	breaks := map[string]string{
		"no WebAssembly":     `Object.defineProperty(window, 'WebAssembly', {configurable: true, value: undefined});`,
		"a script that 404s": `document.getElementById('scan-app').dataset.zxingJs = '/static/js/vendor/missing.js';`,
	}

	for name, brk := range breaks {
		// The default: no stored value.
		reload()
		got := try(`localStorage.removeItem('scan-scanner'); ` + brk)
		name1 := c.eval(`document.getElementById('scan-camera-note').textContent`)
		c.expect("by default, "+name+" falls back to the built-in reader and says so",
			got == "Enhanced scanner could not load, using Built-in" && name1 == got, got)
		stop()

		// Explicit Enhanced: say why, and what to do.
		reload()
		got = try(`localStorage.setItem('scan-scanner', 'enhanced'); ` + brk)
		want := "The camera did not start: The enhanced scanner did not load (the file did not load). Choose Built-in."
		if name == "no WebAssembly" {
			want = "The camera did not start: The enhanced scanner did not load (this browser blocks WebAssembly). Choose Built-in."
		}
		c.expect(
			"with Enhanced chosen, "+name+" says it did not load and to choose Built-in",
			got == want,
			got,
		)

		// Without a built-in reader there is nothing to fall back to.
		reload()
		got = try(`localStorage.removeItem('scan-scanner'); delete window.BarcodeDetector; ` + brk)
		c.expect(
			"without a built-in reader, "+name+" says the enhanced scanner did not load",
			strings.HasPrefix(got, "The camera did not start: The enhanced scanner did not load (") &&
				!strings.Contains(got, "Choose Built-in"),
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
	c.expect("while not allowed the top line says so", strings.Contains(got, "not allowed"), got)

	// Several changes do not touch the box or the line, so the focus stays on Allow.
	got = c.eval(`new Promise(r => {
		const allow = [...document.querySelectorAll('#scan-mv button')].find(b => b.textContent === 'Allow');
		allow.focus();
		let mutations = 0;
		const obs = new MutationObserver((m) => { mutations += m.length; });
		obs.observe(document.getElementById('scan-mv'), {childList: true, subtree: true, characterData: true});
		obs.observe(document.getElementById('scan-mv-target'), {childList: true, subtree: true, characterData: true});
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
		const target = document.getElementById('scan-mv-target');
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
			r([target.textContent, seen.some(t => t.includes('ada')), window.amasserRefreshed > 0].join(' | '));
		}, 1800);
	})`)
	c.expect(
		"an older answer of the refresh does not replace a newer change, not even for a moment",
		got == "Sign in to Master Vault (keyforgegame.com) first. | false | true",
		got,
	)

	// scanAccountAt: the later look wins whatever the order of the answers, and a missing or 0 time falls back to the order of asking.
	c.wait(1100 * time.Millisecond)
	got = c.eval(`new Promise(r => {
		const line = () => document.getElementById('scan-mv-target').textContent;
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
		got == "Decks register to the Master Vault account ada. / Decks register to the Master Vault account ada. / "+
			"Decks register to the Master Vault account bob. / Amasser has no access to Master Vault yet. Allow it above. / "+
			"Decks register to the Master Vault account cy.",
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
			const early = [document.getElementById('scan-mv').textContent, document.getElementById('scan-mv-target').textContent].join(' | ');
			setTimeout(() => r(early + ' || ' + document.getElementById('scan-mv').textContent), 1500);
		}, 200);
	})`)
	c.expect(
		"a change before the first state sets the line under the field, and leaves the box empty until the state arrives",
		got == " | Decks register to the Master Vault account bob. || Master Vault: signed in as ada, bob · not allowedAllow",
		got,
	)

	c.dropScript()
}
